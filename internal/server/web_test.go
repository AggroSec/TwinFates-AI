package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWebHandler(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":          {Data: []byte("<html>app</html>")},
		"assets/index-abc.js": {Data: []byte("console.log('hi')")},
		"favicon.svg":         {Data: []byte("<svg/>")},
	}
	h := newWebHandler(fsys)

	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
		wantCache  string
	}{
		{"root serves index", "/app/", 200, "app", "no-cache"},
		{"client route falls back to index", "/app/campaigns/123", 200, "app", "no-cache"},
		{"asset served and cached", "/app/assets/index-abc.js", 200, "console.log", "immutable"},
		{"top-level static file", "/app/favicon.svg", 200, "<svg/>", ""},
		{"missing asset is a real 404", "/app/assets/gone.js", 404, "", ""},
		{"traversal attempt is rejected", "/app/../go.mod", 400, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" && !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}
			if !strings.Contains(rec.Header().Get("Cache-Control"), tt.wantCache) {
				t.Errorf("Cache-Control = %q, want it to contain %q", rec.Header().Get("Cache-Control"), tt.wantCache)
			}
		})
	}
}
