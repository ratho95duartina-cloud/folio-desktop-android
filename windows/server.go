package main

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed all:web
var embeddedFiles embed.FS

const (
	healthPath  = "/__folio_desktop_health"
	healthToken = "folio-desktop-ok"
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
}

func registerMIMETypes() {
	for ext, typ := range extraMIME {
		_ = mime.AddExtensionType(ext, typ)
	}
}

func contentTypeFor(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if typ, ok := extraMIME[ext]; ok {
		return typ
	}
	if typ := mime.TypeByExtension(ext); typ != "" {
		return typ
	}
	return "application/octet-stream"
}

func newHandler() (http.Handler, error) {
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
		if r.URL.Path == healthPath {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write([]byte(healthToken))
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
			w.Header().Set("Cache-Control", "public, max-age=86400")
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

// startServer binds to a deterministic loopback port so IndexedDB/localStorage
// persist across launches. If another Folio instance already holds the port,
// reuseExisting returns true with its URL.
func startServer() (url string, server *http.Server, reuseExisting bool, err error) {
	handler, err := newHandler()
	if err != nil {
		return "", nil, false, err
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
			return fmt.Sprintf("http://%s/", addr), nil, true, nil
		}
	}

	if ln == nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", nil, false, err
		}
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = srv.Serve(ln)
	}()

	return fmt.Sprintf("http://%s/", ln.Addr().String()), srv, false, nil
}
