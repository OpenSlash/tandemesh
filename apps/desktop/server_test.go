package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOwnPagesOnly(t *testing.T) {
	h := ownPagesOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, tt := range []struct {
		name, host, origin string
		want               int
	}{
		{"the console", "127.0.0.1:56058", "http://127.0.0.1:56058", http.StatusNoContent},
		{"a navigation or a tool", "127.0.0.1:56058", "", http.StatusNoContent},
		{"by name", "localhost:56058", "http://localhost:56058", http.StatusNoContent},
		{"a page on another port", "127.0.0.1:56058", "http://127.0.0.1:5173", http.StatusForbidden},
		{"a website", "127.0.0.1:56058", "https://evil.example", http.StatusForbidden},
		{"a page without an origin", "127.0.0.1:56058", "null", http.StatusForbidden},
		{"a website whose name points here", "evil.example:56058", "http://evil.example:56058", http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/runs", nil)
			req.Host = tt.host
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("got %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
