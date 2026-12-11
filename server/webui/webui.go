// Package webui serves the built web app (web/dist, copied in by `make web`)
// from the binary. Unknown paths get index.html so client routes work, but
// it never answers for /api/ or /healthz.
package webui

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed all:dist
var embedded embed.FS

type file struct {
	body []byte
	etag string
}

// Handler serves the app from the embedded dist directory.
func Handler() http.Handler { return New(mustSub(embedded, "dist")) }

func mustSub(f fs.FS, dir string) fs.FS {
	s, err := fs.Sub(f, dir)
	if err != nil {
		panic(err)
	}
	return s
}

// New serves the app in root. Everything is read and hashed once.
func New(root fs.FS) http.Handler {
	files := map[string]file{}
	_ = fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path.Base(p), ".") {
			return nil
		}
		b, err := fs.ReadFile(root, p)
		if err != nil {
			return nil
		}
		sum := sha256.Sum256(b)
		files["/"+p] = file{body: b, etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
		return nil
	})
	return &handler{files: files}
}

type handler struct{ files map[string]file }

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == "/healthz" || p == "/api" || strings.HasPrefix(p, "/api/") {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found","message":"no such endpoint"}` + "\n"))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := path.Clean(p)
	f, ok := h.files[name]
	switch {
	case ok && name != "/index.html":
		if strings.HasPrefix(name, "/assets/") {
			// Vite puts a content hash in every file name here.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			// Fonts, images: stable names, so revalidate (cheap with the ETag).
			w.Header().Set("Cache-Control", "public, max-age=3600, must-revalidate")
		}
	case path.Ext(name) != "" && name != "/index.html":
		http.NotFound(w, r)
		return
	default:
		// A client route (or /index.html): the app shell, never cached.
		f, ok = h.files["/index.html"]
		if !ok {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write([]byte("Erid\n\nThe web app isn't built into this binary. Run `make web`, then rebuild.\n"))
			return
		}
		name = "/index.html"
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("ETag", f.etag)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(f.body))
}
