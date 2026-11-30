package runtimebroker

import "testing"

func TestRegistryResolvesProviderIDs(t *testing.T) {
	registry := NewRegistry()
	if got := registry.For("codex-cli").Capabilities().ResumeMode; got != ResumeThread {
		t.Fatalf("codex resume mode = %s", got)
	}
	if got := registry.For("claude").Capabilities().ResumeMode; got != ResumeSession {
		t.Fatalf("claude resume mode = %s", got)
	}
	if got := registry.For("dsh").Capabilities().ResumeMode; got != ResumeACPLoad {
		t.Fatalf("dsh resume mode = %s", got)
	}
}

func TestCodexDetectsActiveWriter(t *testing.T) {
	owner := NewRegistry().For("codex").DetectOwner(Binding{}, "thread 01abc already has an active writer")
	if owner.Kind != OwnerTerminal {
		t.Fatalf("owner = %s", owner.Kind)
	}
}

func TestClaudeDoesNotClaimProviderLock(t *testing.T) {
	if NewRegistry().For("claude").Capabilities().ProviderWriterLock {
		t.Fatal("claude must not claim a provider writer lock")
	}
}

func TestClaudeDetectsRunningSession(t *testing.T) {
	previous := scanProcesses
	scanProcesses = func() []processInfo {
		return []processInfo{{PID: 42, Command: "node claude --resume 01abc"}}
	}
	defer func() { scanProcesses = previous }()

	owner := NewRegistry().For("claude").DetectOwner(Binding{BackendSession: "01abc"}, "")
	if owner.Kind != OwnerTerminal || owner.PID != 42 {
		t.Fatalf("owner = %#v", owner)
	}
}

func TestScanNativeFiltersAndMarksServers(t *testing.T) {
	previous := scanProcesses
	scanProcesses = func() []processInfo {
		return []processInfo{
			{PID: 1, Command: "codex.exe resume"},
			{PID: 2, Command: "codex.exe app-server --listen ws://127.0.0.1:1"},
			{PID: 3, Command: "claude --resume abc"},
		}
	}
	defer func() { scanProcesses = previous }()

	items := ScanNative("codex")
	if len(items) != 2 || items[0].PID != 1 || items[1].PID != 2 {
		t.Fatalf("items = %#v", items)
	}
	if items[0].Kind != "tui" || items[1].Kind != "server" {
		t.Fatalf("kinds = %q %q", items[0].Kind, items[1].Kind)
	}
}
