package scriptmodel

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Dir is a temporary folder for an agent. One that was just stopped may still
// be writing there, which t.TempDir would call a failure.
func Dir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "agent-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range 50 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("%s is still in use", dir)
	})
	return dir
}

// Codex points Codex at the model for the length of the test.
func (s *Server) Codex(t *testing.T) {
	t.Helper()
	home := Dir(t)
	config := "model = \"" + Name + "\"\nmodel_provider = \"p\"\n[model_providers.p]\nname = \"p\"\nwire_api = \"responses\"\nexperimental_bearer_token = \"" + Key + "\"\nbase_url = \"" + s.URL + "/v1\"\n"
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", home)
}
