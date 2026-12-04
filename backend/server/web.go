package server

import (
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// webHandler serves the static web frontend from dir. Unknown paths get
// index.html so that client-side routes survive a reload; /api and missing
// build assets stay real 404s.
func webHandler(dir string) http.HandlerFunc {
	files := os.DirFS(dir)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":"not found"}`))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if info, err := fs.Stat(files, name); err != nil || info.IsDir() || name == "index.html" {
			if strings.HasPrefix(name, "_app/") {
				http.NotFound(w, r)
				return
			}
			name = "index.html"
		}

		h := w.Header()
		// The page carries its own policy in a <meta> tag, with the hash of its
		// bootstrap script. frame-ancestors only works as a header.
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		if strings.HasPrefix(name, "_app/immutable/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "no-cache")
		}

		f, err := files.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		content, seekable := f.(io.ReadSeeker)
		if err != nil || !seekable {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		// ServeContent, unlike ServeFile, never redirects /index.html.
		http.ServeContent(w, r, name, info.ModTime(), content)
	}
}
