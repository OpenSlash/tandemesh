package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPickDirectoryRequiresHeader(t *testing.T) {
	c := &updateController{}
	for _, path := range []string{"/desktop/pick-directory", "/desktop/pick-files", "/desktop/open-url"} {
		rec := httptest.NewRecorder()
		c.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s without header: %d", path, rec.Code)
		}
	}
}

func TestStartDirectory(t *testing.T) {
	dir := t.TempDir()
	if got := startDirectory("  " + dir + " "); got != dir {
		t.Fatalf("existing dir = %q", got)
	}
	if got := startDirectory(dir + "/missing"); got != "" {
		t.Fatalf("missing dir = %q", got)
	}
	if got := startDirectory(""); got != "" {
		t.Fatalf("empty = %q", got)
	}
}

func TestOpenURLOpensOnlyWebPages(t *testing.T) {
	for raw, want := range map[string]bool{
		"http://127.0.0.1:18777/api/v1/integrations/github/app/manifest": true,
		"http://localhost:5000/x":                      true,
		"https://github.com/settings/applications/new": true,
		"https://127.0.0.1/x":                          true,
		"http://evil.example/x":                        false,
		"https:///x":                                   false,
		"file:///etc/passwd":                           false,
		"javascript:alert(1)":                          false,
	} {
		if got := openableURL(raw); got != want {
			t.Errorf("openableURL(%q) = %v, want %v", raw, got, want)
		}
	}
}
