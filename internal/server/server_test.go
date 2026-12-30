package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/AggroSec/dm-ai-backend/internal/config"
)

// Building the full route table panics on conflicting patterns, so this catches
// route clashes (e.g. the web client's catch-alls vs the API) without a database.
func TestRegisterRoutes(t *testing.T) {
	webDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html>app</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := New(&config.Config{WebDir: webDir}, nil).RegisterRoutes()

	tests := []struct {
		method, path string
		wantStatus   int
		wantLocation string
	}{
		{"GET", "/", http.StatusFound, "/app/"},
		{"GET", "/app", http.StatusMovedPermanently, "/app/"},
		{"GET", "/app/", http.StatusOK, ""},
		{"GET", "/app/campaigns/123", http.StatusOK, ""},
		{"GET", "/campaigns", http.StatusUnauthorized, ""},              // API still wins over the client
		{"GET", "/campaigns/abc/messages", http.StatusUnauthorized, ""}, // new route requires auth
		{"GET", "/campaigns/abc/turn", http.StatusUnauthorized, ""},
		{"GET", "/nope", http.StatusNotFound, ""}, // no catch-all outside /app/
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if loc := rec.Header().Get("Location"); loc != tt.wantLocation {
				t.Errorf("Location = %q, want %q", loc, tt.wantLocation)
			}
		})
	}
}

func TestRegisterRoutesWithoutWebBuild(t *testing.T) {
	h := New(&config.Config{WebDir: t.TempDir()}, nil).RegisterRoutes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/app/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("with no web build, /app/ should 404, got %d", rec.Code)
	}
}
