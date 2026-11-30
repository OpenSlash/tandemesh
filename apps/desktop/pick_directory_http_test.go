package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPickDirectoryRequiresHeader(t *testing.T) {
	c := &updateController{}
	rec := httptest.NewRecorder()
	c.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/desktop/pick-directory", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("pick without header: %d", rec.Code)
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
