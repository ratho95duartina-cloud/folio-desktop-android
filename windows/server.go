package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed all:web
var embeddedFiles embed.FS

const (
	healthPath    = "/__folio_desktop_health"
	healthToken   = "folio-desktop-ok"
	inboxPath     = "/__folio_inbox"
	inboxFilePref = "/__folio_inbox/"
	inboxAddPath  = "/__folio_inbox/add"
)

var fixedPorts = []int{47193, 47194, 47195, 47196, 47197, 47198, 47199, 47200}

var extraMIME = map[string]string{
	".html":        "text/html; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".webmanifest": "application/manifest+json; charset=utf-8",
	".wasm":        "application/wasm",
	".woff2":       "font/woff2",
	".ttf":         "font/ttf",
	".pfb":         "application/octet-stream",
	".bcmap":       "application/octet-stream",
	".bin":         "application/octet-stream",
	".webp":        "image/webp",
	".png":         "image/png",
	".svg":         "image/svg+xml",
	".ico":         "image/x-icon",
	".txt":         "text/plain; charset=utf-8",
	".md":          "text/markdown; charset=utf-8",
	".pdf":         "application/pdf",
	".epub":        "application/epub+zip",
}

type inboxItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	path string
}

type fileInbox struct {
	mu       sync.Mutex
	items    map[string]inboxItem
	pending  []inboxItem
	onNotify func()
}

func newFileInbox() *fileInbox {
	return &fileInbox{
		items: make(map[string]inboxItem),
	}
}

func randomID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func isSupportedBookPath(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	return ext == ".pdf" || ext == ".epub" || ext == ".txt" || ext == ".md" || ext == ".zip"
}

func (in *fileInbox) addFiles(paths []string) int {
	added := 0
	in.mu.Lock()
	for _, p := range paths {
		clean := filepath.Clean(p)
		if !isSupportedBookPath(clean) {
			continue
		}
		info, err := os.Stat(clean)
		if err != nil || info.IsDir() {
			continue
		}
		item := inboxItem{
			ID:   randomID(),
			Name: filepath.Base(clean),
			Type: contentTypeFor(clean),
			path: clean,
		}
		in.items[item.ID] = item
		in.pending = append(in.pending, item)
		added++
	}
	notify := in.onNotify
	in.mu.Unlock()
	if added > 0 && notify != nil {
		notify()
	}
	return added
}

func (in *fileInbox) drain() []inboxItem {
	in.mu.Lock()
	defer in.mu.Unlock()
	out := make([]inboxItem, len(in.pending))
	copy(out, in.pending)
	in.pending = nil
	return out
}

func (in *fileInbox) take(id string) (inboxItem, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	item, ok := in.items[id]
	if ok {
		delete(in.items, id)
	}
	return item, ok
}

func registerMIMETypes() {
	for ext, typ := range extraMIME {
		_ = mime.AddExtensionType(ext, typ)
	}
}

func contentTypeFor(name string) string {
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(name, "\\", "/")))
	if typ, ok := extraMIME[ext]; ok {
		return typ
	}
	if typ := mime.TypeByExtension(ext); typ != "" {
		return typ
	}
	return "application/octet-stream"
}

func newHandler(inbox *fileInbox) (http.Handler, error) {
	registerMIMETypes()
	sub, err := fs.Sub(embeddedFiles, "web")
	if err != nil {
		return nil, err
	}
	indexHTML, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		return nil, err
	}
	fileServer := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case healthPath:
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write([]byte(healthToken))
			return

		case inboxPath:
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if inbox == nil {
				_, _ = w.Write([]byte("[]"))
				return
			}
			_ = json.NewEncoder(w).Encode(inbox.drain())
			return

		case inboxAddPath:
			if r.Method != http.MethodPost || inbox == nil {
				http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
				return
			}
			// Only accept local loopback IPC calls
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil || (host != "127.0.0.1" && host != "::1") {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			var req struct {
				Paths []string `json:"paths"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
				http.Error(w, "Bad Request", http.StatusBadRequest)
				return
			}
			inbox.addFiles(req.Paths)
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if strings.HasPrefix(r.URL.Path, inboxFilePref) && inbox != nil {
			id := strings.TrimPrefix(r.URL.Path, inboxFilePref)
			item, ok := inbox.take(id)
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", item.Type)
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, item.path)
			return
		}

		cleanPath := path.Clean(r.URL.Path)
		if cleanPath == "/" || cleanPath == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			_, _ = w.Write(indexHTML)
			return
		}

		if cleanPath == "/sw.js" || cleanPath == "/manifest.webmanifest" {
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}

		// Override MIME explicitly so Windows registry settings never break ES modules.
		w.Header().Set("Content-Type", contentTypeFor(cleanPath))

		fileServer.ServeHTTP(w, r)
	}), nil
}

func isFolioRunning(addr string) bool {
	client := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := client.Get("http://" + addr + healthPath)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	return err == nil && strings.TrimSpace(string(body)) == healthToken
}

func forwardFilesToExisting(addr string, paths []string) {
	if len(paths) == 0 {
		return
	}
	body, err := json.Marshal(map[string][]string{"paths": paths})
	if err != nil {
		return
	}
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Post("http://"+addr+inboxAddPath, "application/json", bytes.NewReader(body))
	if err == nil {
		_ = resp.Body.Close()
	}
}

// startServer binds to a deterministic loopback port so IndexedDB/localStorage
// persist across launches. If another Folio instance already holds the port,
// reuseExisting returns true with its URL and forwards any CLI file paths.
func startServer(initialPaths []string) (url string, server *http.Server, inbox *fileInbox, reuseExisting bool, err error) {
	inbox = newFileInbox()
	if len(initialPaths) > 0 {
		inbox.addFiles(initialPaths)
	}
	handler, err := newHandler(inbox)
	if err != nil {
		return "", nil, nil, false, err
	}

	var ln net.Listener
	for _, port := range fixedPorts {
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		l, listenErr := net.Listen("tcp", addr)
		if listenErr == nil {
			ln = l
			break
		}
		if isFolioRunning(addr) {
			forwardFilesToExisting(addr, initialPaths)
			return fmt.Sprintf("http://%s/", addr), nil, nil, true, nil
		}
	}

	if ln == nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", nil, nil, false, err
		}
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = srv.Serve(ln)
	}()

	return fmt.Sprintf("http://%s/", ln.Addr().String()), srv, inbox, false, nil
}
