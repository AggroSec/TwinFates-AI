package server

import (
	"crypto/sha256"
	"encoding/hex"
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
// It returns the build's version (see webVersion), or "" without a build.
func (s *Server) registerWeb(mux *http.ServeMux) string {
	fsys := os.DirFS(s.cfg.WebDir)
	index, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		log.Printf(" | [Web] no web build at %q (run `make web-build`), web client disabled", s.cfg.WebDir)
		return ""
	}

	mux.Handle("GET "+webPrefix, newWebHandler(fsys))
	mux.Handle("GET /app", http.RedirectHandler(webPrefix, http.StatusMovedPermanently))
	mux.Handle("GET /{$}", http.RedirectHandler(webPrefix, http.StatusFound))
	version := webVersion(index)
	log.Printf(" | [Web] serving web client %s from %q at %s", version, s.cfg.WebDir, webPrefix)
	return version
}

// webVersion names a web build by its index.html, which lists the build's
// fingerprinted assets, so every rebuild with changes gets a new version.
func webVersion(index []byte) string {
	sum := sha256.Sum256(index)
	return hex.EncodeToString(sum[:6])
}

// appVersionHeader carries the web build's version on every response. An open
// tab compares it with the version it loaded with, and offers a reload when
// the server has a newer build.
const appVersionHeader = "X-App-Version"

func withAppVersion(next http.Handler, version string) http.Handler {
	if version == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(appVersionHeader, version)
		next.ServeHTTP(w, r)
	})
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
