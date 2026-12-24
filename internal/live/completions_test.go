package live

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/agent-bridge/protocol"
)

func TestListDirStaysInSessionFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := New(Config{WorkingDir: root}, nil)

	got := b.listDir(protocol.ListDirPayload{Query: "main", Recursive: true, RequestID: "r1"})
	if got.Error != "" || got.RequestID != "r1" || len(got.Entries) != 1 || got.Entries[0].Name != "main.go" {
		t.Fatalf("listing = %+v", got)
	}
	for _, path := range []string{"..", filepath.Dir(root), "../x"} {
		if got := b.listDir(protocol.ListDirPayload{Path: path}); got.Error == "" {
			t.Fatalf("%s listed: %+v", path, got)
		}
	}
}

func TestListDirDoesNotFollowLinksOut(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(outside, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "sub", "private.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "out")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	b := New(Config{WorkingDir: root}, nil)
	if got := b.listDir(protocol.ListDirPayload{Path: "out/sub"}); got.Error == "" {
		t.Fatalf("listed: %+v", got)
	}
}

func TestInputWaitsForItsFolder(t *testing.T) {
	var frames []protocol.Message
	b := New(Config{BeforeTurn: func() (bool, error) { return false, os.ErrNotExist }}, nil)
	b.session = &fakeACP{}
	b.SetExternalSink(func(m protocol.Message) { frames = append(frames, m) })
	if err := b.Input("hello"); err == nil || len(frames) != 1 || frames[0].Type != protocol.TypeError {
		t.Fatalf("the person was not told: %v %+v", err, frames)
	}
}

// fakeACP stands in for an ACP session: it switches models and nothing else.
type fakeACP struct{ model string }

func (f *fakeACP) SendInput(string) error                                     { return nil }
func (f *fakeACP) Interrupt() error                                           { return nil }
func (f *fakeACP) RespondPermission(protocol.PermissionResponsePayload) error { return nil }
func (f *fakeACP) Stop() error                                                { return nil }
func (f *fakeACP) SessionID() string                                          { return "s" }
func (f *fakeACP) RuntimeID() string                                          { return "acp" }
func (f *fakeACP) RuntimeSessionID() string                                   { return "s" }
func (f *fakeACP) Commands(string) []protocol.SlashCommandEntry               { return nil }
func (f *fakeACP) SetModel(model string) error                                { f.model = model; return nil }

func TestApplyConfigOnACPSession(t *testing.T) {
	acp := &fakeACP{}
	b := New(Config{}, nil)
	b.session = acp

	if err := b.applyConfig(protocol.SessionConfigPayload{Model: "m2", ApplyModel: true}); err != nil || acp.model != "m2" {
		t.Fatalf("model switch: err=%v model=%q", err, acp.model)
	}
	// A model sent along without apply_model is the current one, not a request.
	if err := b.applyConfig(protocol.SessionConfigPayload{Model: "m3"}); err != nil || acp.model != "m2" {
		t.Fatalf("unapplied model: err=%v model=%q", err, acp.model)
	}
	if err := b.applyConfig(protocol.SessionConfigPayload{PermissionMode: "plan"}); err == nil {
		t.Fatal("an ACP session took a permission mode")
	}
}

func TestApplyConfigWithoutSession(t *testing.T) {
	if err := New(Config{}, nil).applyConfig(protocol.SessionConfigPayload{Model: "m", ApplyModel: true}); err == nil {
		t.Fatal("applied config without a session")
	}
}

// An ACP session takes no permission or sandbox mode, so its first keepalive
// names none even when agentd was started with defaults for native sessions.
func TestStartKeepaliveOmitsModesForACP(t *testing.T) {
	b := New(Config{PermissionMode: "default", SandboxMode: "workspace-write", WorkingDir: "/w"}, nil)
	payload, ok := b.startKeepalive(&fakeACP{}).Payload.(protocol.KeepalivePayload)
	if !ok {
		t.Fatal("keepalive payload type")
	}
	if payload.PermissionMode != "" || payload.SandboxMode != "" || payload.Cwd != "/w" {
		t.Fatalf("ACP keepalive = %+v", payload)
	}
}
