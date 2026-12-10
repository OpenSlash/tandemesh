//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Quitting ends terminals; quitting to update leaves them running.
func TestQuitStopsTerminalsUnlessUpdating(t *testing.T) {
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	fake := filepath.Join(dir, "agentd")
	script := "#!/bin/sh\necho \"$@\" >> " + calls + "\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TANDEMESH_AGENTD_BIN", fake)
	dataDir := filepath.Join(dir, "data")
	t.Cleanup(func() { keepTerminals.Store(false) })

	stopTerminalsOnQuit(dataDir)
	got, err := os.ReadFile(calls)
	if err != nil {
		t.Fatalf("quitting did not stop terminals: %v", err)
	}
	want := "stop-terminals -state " + desktopAgentdState(dataDir)
	if strings.TrimSpace(string(got)) != want {
		t.Fatalf("agentd ran with %q, want %q", got, want)
	}

	keepTerminals.Store(true)
	stopTerminalsOnQuit(dataDir)
	if again, _ := os.ReadFile(calls); string(again) != string(got) {
		t.Fatalf("quitting to update stopped terminals: %q", again)
	}
}
