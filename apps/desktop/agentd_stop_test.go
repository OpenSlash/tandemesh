//go:build !windows

package main

import (
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestHelperAgentd stands in for agentd: it exits cleanly on interrupt.
func TestHelperAgentd(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_AGENTD") != "1" {
		return
	}
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	select {
	case <-c:
		os.Exit(0)
	case <-time.After(30 * time.Second):
		os.Exit(3)
	}
}

// Quitting interrupts agentd so it can hand its runs back, rather than
// killing it.
func TestStopInterruptsAgentd(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperAgentd$")
	cmd.Env = append(os.Environ(), "GO_WANT_HELPER_AGENTD=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // let the helper install its handler
	start := time.Now()
	(&localAgentd{cmd: cmd}).Stop()
	if !cmd.ProcessState.Exited() || cmd.ProcessState.ExitCode() != 0 {
		t.Fatalf("agentd did not exit on interrupt: %v", cmd.ProcessState)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("stop took %s", d)
	}
}

// The desktop's agentd moves to its own state file and takes the machine
// tokens along, so it stays the same machine.
func TestDesktopAgentdStateTakesTokensAlong(t *testing.T) {
	config := t.TempDir()
	t.Setenv("HOME", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("APPDATA", config)
	t.Setenv("LOCALAPPDATA", config)
	shared := sharedAgentdState()
	if err := os.MkdirAll(filepath.Dir(shared), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shared, []byte(`{"planes":{"http://plane":"mch_token"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(t.TempDir(), "Tandemesh")
	own := desktopAgentdState(dataDir)
	raw, err := os.ReadFile(own)
	if err != nil || !strings.Contains(string(raw), "mch_token") {
		t.Fatalf("own state %s: %q, %v", own, raw, err)
	}
	if _, err := os.Stat(shared); !os.IsNotExist(err) {
		t.Fatalf("shared state left for a standalone agentd that is not installed: %v", err)
	}
	if again := desktopAgentdState(dataDir); again != own {
		t.Fatalf("second launch uses %s, want %s", again, own)
	}
}
