package server

import (
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
)

const webPrefix = "/app/"

// registerWeb serves the built web client from cfg.WebDir under /app/.
// The API lives at the root (/campaigns, /characters, ...), so the client sits
// under its own prefix: a browser refresh on a client route never hits the API.
// If the build is missing, the API still runs and only the web client is skipped.
func (s *Server) registerWeb(mux *http.ServeMux) {
	fsys := os.DirFS(s.cfg.WebDir)
	if _, err := fs.Stat(fsys, "index.html"); err != nil {
		log.Printf(" | [Web] no web build at %q (run `make web-build`), web client disabled", s.cfg.WebDir)
		return
	}

	mux.Handle("GET "+webPrefix, newWebHandler(fsys))
	mux.Handle("GET /app", http.RedirectHandler(webPrefix, http.StatusMovedPermanently))
	mux.Handle("GET /{$}", http.RedirectHandler(webPrefix, http.StatusFound))
	log.Printf(" | [Web] serving web client from %q at %s", s.cfg.WebDir, webPrefix)
}

// newWebHandler serves static files, falling back to index.html for client-side
// routes (single-page app). Missing files that look like assets get a real 404.
func newWebHandler(fsys fs.FS) http.Handler {
	fileServer := http.StripPrefix(webPrefix, http.FileServerFS(fsys))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, webPrefix)

		if name != "" && fs.ValidPath(name) {
			if info, err := fs.Stat(fsys, name); err == nil && !info.IsDir() {
				// Vite fingerprints everything in assets/, so it can be cached forever
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}

		// index.html must never be cached, or browsers keep old asset names after a rebuild
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, fsys, "index.html")
	})
}
