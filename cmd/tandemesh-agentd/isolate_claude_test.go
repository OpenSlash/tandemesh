package main

import (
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
	srv.Claude(t)
	worksIsolated(t, "claude", adapter)
}
