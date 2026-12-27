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
	// Where Codex has no sandbox, as on Windows, it has the model review each
	// command, which a scripted one cannot; the user is asked instead.
	config := "model = \"" + Name + "\"\napprovals_reviewer = \"user\"\nmodel_provider = \"p\"\n[model_providers.p]\nname = \"p\"\nwire_api = \"responses\"\nexperimental_bearer_token = \"" + Key + "\"\nbase_url = \"" + s.URL + "/v1\"\n"
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", home)
}

// Claude points Claude Code at the model for the length of the test.
func (s *Server) Claude(t *testing.T) {
	t.Helper()
	home := Dir(t)
	settings := `{"env": {"ANTHROPIC_BASE_URL": "` + s.URL + `", "ANTHROPIC_API_KEY": "` + Key + `"}}`
	if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "")
}
