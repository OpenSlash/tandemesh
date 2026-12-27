package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/scriptmodel"
)

// The real Claude Code works inside the real sandbox, with a model that costs
// nothing and is on this computer.
func TestIsolatedClaudeWorks(t *testing.T) {
	adapter := os.Getenv("TANDEMESH_TEST_CLAUDE")
	if adapter == "" {
		t.Skip("set TANDEMESH_TEST_CLAUDE to the claude-agent-acp command")
	}
	// Claude Code runs commands in Git's shell on Windows.
	srv := scriptmodel.New(t, posixWork(filepath.ToSlash(secretOutside(t))))
	dir := t.TempDir()
	settings, _ := json.Marshal(map[string]any{"env": map[string]string{"ANTHROPIC_BASE_URL": srv.URL, "ANTHROPIC_API_KEY": "test-key"}})
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), settings, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "")
	worksIsolated(t, "claude", adapter)
}
