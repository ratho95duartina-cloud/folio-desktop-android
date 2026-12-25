package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestEmbeddedAssetsAndServiceWorker(t *testing.T) {
	handler, err := newHandler()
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
