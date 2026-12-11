package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>Erid</title>")},
		"assets/index-abc.js":  {Data: []byte("console.log(1)")},
		"fonts/gambetta.woff2": {Data: []byte("woff2")},
		".keep":                {Data: nil},
	}
}

func get(t *testing.T, h http.Handler, method, path string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestServesAppAndFallsBack(t *testing.T) {
	h := New(testFS())
	for _, p := range []string{"/", "/signin", "/settings/devices", "/index.html"} {
		w := get(t, h, "GET", p)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "<title>Erid") {
			t.Fatalf("%s: %d %q", p, w.Code, w.Body.String())
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("%s: cache-control %q", p, cc)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("%s: content-type %q", p, ct)
		}
	}
}

func TestCacheHeaders(t *testing.T) {
	h := New(testFS())
	w := get(t, h, "GET", "/assets/index-abc.js")
	if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("hashed asset: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
	w = get(t, h, "GET", "/fonts/gambetta.woff2")
	if w.Code != 200 || strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("font: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
	etag := w.Header().Get("ETag")
	if w := get(t, h, "GET", "/fonts/gambetta.woff2", "If-None-Match", etag); w.Code != http.StatusNotModified {
		t.Fatalf("etag revalidation: %d", w.Code)
	}
}

func TestNeverShadowsAPI(t *testing.T) {
	h := New(testFS())
	for _, p := range []string{"/api/nope", "/api/auth/whatever", "/api", "/healthz"} {
		w := get(t, h, "GET", p)
		if w.Code != 404 || strings.Contains(w.Body.String(), "<title>") {
			t.Fatalf("%s: %d %q", p, w.Code, w.Body.String())
		}
	}
}

func TestMissingFilesAndMethods(t *testing.T) {
	h := New(testFS())
	if w := get(t, h, "GET", "/assets/missing.js"); w.Code != 404 {
		t.Fatalf("missing asset: %d", w.Code)
	}
	if w := get(t, h, "GET", "/.keep"); w.Code != 404 {
		t.Fatalf("dotfile: %d", w.Code)
	}
	if w := get(t, h, "POST", "/signin"); w.Code != 405 {
		t.Fatalf("post: %d", w.Code)
	}
}

func TestPlaceholderWithoutBuild(t *testing.T) {
	h := New(fstest.MapFS{".keep": {}})
	w := get(t, h, "GET", "/")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "make web") {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
}

func TestEmbeddedBuilds(t *testing.T) {
	// Works with or without a web build copied in.
	if w := get(t, Handler(), "GET", "/"); w.Code != 200 {
		t.Fatalf("embedded: %d", w.Code)
	}
}
