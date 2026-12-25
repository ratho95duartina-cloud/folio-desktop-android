package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEmbeddedAssetsAndServiceWorker(t *testing.T) {
	handler, err := newHandler(newFileInbox())
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}

	// Health check
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, healthPath, nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != healthToken {
		t.Fatalf("health check failed: %d %q", rec.Code, rec.Body.String())
	}

	// Root index.html
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / returned %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("GET / unexpected Content-Type: %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("GET / unexpected Cache-Control: %q", cc)
	}

	// Parse FILES array from sw.js and confirm every single file serves 200 OK
	swBytes, err := os.ReadFile("web/sw.js")
	if err != nil {
		t.Fatalf("read web/sw.js: %v", err)
	}
	re := regexp.MustCompile(`const FILES = (\[.*?\]);`)
	m := re.FindSubmatch(swBytes)
	if len(m) != 2 {
		t.Fatalf("could not parse FILES from sw.js")
	}
	var files []string
	if err := json.Unmarshal(m[1], &files); err != nil {
		t.Fatalf("unmarshal FILES: %v", err)
	}

	for _, f := range files {
		reqPath := "/" + strings.TrimPrefix(f, "./")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, reqPath, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s returned %d", reqPath, rec.Code)
		}
		if strings.HasSuffix(reqPath, ".js") || strings.HasSuffix(reqPath, ".mjs") {
			if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
				t.Errorf("GET %s unexpected Content-Type: %q", reqPath, ct)
			}
		}
		if strings.HasSuffix(reqPath, ".webmanifest") {
			if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "manifest+json") {
				t.Errorf("GET %s unexpected Content-Type: %q", reqPath, ct)
			}
		}
	}
	t.Logf("Verified all %d files listed in sw.js", len(files))
}

func TestDesktopFileInboxFlow(t *testing.T) {
	tmp := t.TempDir()
	sample := filepath.Join(tmp, "livro.txt")
	if err := os.WriteFile(sample, []byte("Capitulo 1"), 0o644); err != nil {
		t.Fatalf("write sample: %v", err)
	}

	inbox := newFileInbox()
	handler, err := newHandler(inbox)
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}

	payload, _ := json.Marshal(map[string][]string{"paths": {sample}})
	req := httptest.NewRequest(http.MethodPost, inboxAddPath, bytes.NewReader(payload))
	req.RemoteAddr = "127.0.0.1:55555"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST %s returned %d", inboxAddPath, rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, inboxPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s returned %d", inboxPath, rec.Code)
	}
	var list []inboxItem
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("unmarshal inbox: %v", err)
	}
	if len(list) != 1 || list[0].Name != "livro.txt" {
		t.Fatalf("unexpected inbox items: %+v", list)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, inboxFilePref+list[0].ID, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "Capitulo 1" {
		t.Fatalf("GET inbox file returned %d %q", rec.Code, rec.Body.String())
	}
}
