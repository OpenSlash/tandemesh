package mobiletailnet

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSandboxEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("TMPDIR", "/already/set")
	if err := sandboxEnv(dir); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("XDG_CACHE_HOME"); got != filepath.Join(dir, "cache") {
		t.Errorf("XDG_CACHE_HOME = %q", got)
	}
	if got := os.Getenv("TMPDIR"); got != "/already/set" {
		t.Errorf("TMPDIR = %q, want it kept", got)
	}
}
