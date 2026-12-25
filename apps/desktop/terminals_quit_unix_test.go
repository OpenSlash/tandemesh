//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Quitting leaves terminals running, unless the person wants them ended.
func TestQuitEndsTerminalsOnlyWhenAsked(t *testing.T) {
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	fake := filepath.Join(dir, "agentd")
	script := "#!/bin/sh\necho \"$@\" >> " + calls + "\necho '{\"open\":3,\"busy\":2}'\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TANDEMESH_AGENTD_BIN", fake)
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { keepTerminals.Store(false); endTerminals.Store(false) })
	want := "stop-terminals -state " + desktopAgentdState(dataDir)

	for _, tc := range []struct {
		name            string
		mode            string
		updating, asked bool
		ends            bool
	}{
		{name: "by default"},
		{name: "set to keep", mode: quitKeep},
		{name: "answered end all", asked: true, ends: true},
		{name: "set to end", mode: quitEnd, ends: true},
		{name: "updating", mode: quitEnd, updating: true},
	} {
		_ = os.Remove(calls)
		if err := os.WriteFile(quitModePath(dataDir), []byte(tc.mode), 0o600); err != nil {
			t.Fatal(err)
		}
		keepTerminals.Store(tc.updating)
		endTerminals.Store(tc.asked)
		stopTerminalsOnQuit(dataDir)
		got, _ := os.ReadFile(calls)
		if ran := strings.TrimSpace(string(got)) == want; ran != tc.ends || !tc.ends && len(got) > 0 {
			t.Errorf("%s: agentd ran with %q", tc.name, got)
		}
	}
	if n := busyTerminals(dataDir); n != 2 {
		t.Errorf("busy terminals = %d, want 2", n)
	}
}
