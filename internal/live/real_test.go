package live

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/agent-bridge/protocol"

	"github.com/OpenSlash/tandemesh/internal/scriptmodel"
)

// turnOf sends a message and returns the frames up to the turn's end,
// allowing every tool the agent asks for.
func turnOf(t *testing.T, b *Bridge, text string) []protocol.Message {
	t.Helper()
	frames := make(chan protocol.Message, 1024)
	b.SetExternalSink(func(m protocol.Message) { frames <- m })
	defer b.SetExternalSink(nil)
	if err := b.Input(text); err != nil {
		t.Fatal(err)
	}
	var seen []protocol.Message
	deadline := time.After(90 * time.Second)
	for {
		select {
		case m := <-frames:
			seen = append(seen, m)
			switch p := m.Payload.(type) {
			case protocol.PermissionRequestPayload:
				if err := b.RespondPermission(protocol.PermissionResponsePayload{RequestID: p.RequestID, Approved: true}); err != nil {
					t.Error(err)
				}
			case protocol.TurnEndPayload:
				if p.Status != protocol.TurnCompleted {
					t.Errorf("the turn ended %q", p.Status)
				}
				return seen
			}
		case <-deadline:
			t.Fatalf("the turn did not end; frames: %+v", seen)
		}
	}
}

func said(frames []protocol.Message) string {
	var out strings.Builder
	for _, m := range frames {
		if p, ok := m.Payload.(protocol.TextPayload); ok {
			out.WriteString(p.Data)
		}
	}
	return out.String()
}

// worksNatively has the real CLI take a turn that runs a command, and then
// go on with the conversation in a new process.
func worksNatively(t *testing.T, cfg Config, model *scriptmodel.Server) {
	cfg.WorkingDir = scriptmodel.Dir(t)
	b := New(cfg, nil)
	if err := b.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := said(turnOf(t, b, "make the file")); !strings.Contains(got, scriptmodel.Reply) {
		t.Errorf("the reply is missing: %s", got)
	}
	if raw, err := os.ReadFile(filepath.Join(cfg.WorkingDir, "made.txt")); err != nil || strings.TrimSpace(string(raw)) != "made" {
		t.Errorf("made.txt = %q, %v", raw, err)
	}
	thread := b.currentSession().RuntimeSessionID()
	if thread == "" {
		thread = b.SessionID()
	}
	if err := b.Stop(); err != nil {
		t.Error(err)
	}

	cfg.Resume, cfg.SessionID, cfg.RuntimeSessionID = true, thread, thread
	b = New(cfg, nil)
	if err := b.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	turnOf(t, b, "and then")
	if last := model.LastRequest(); !strings.Contains(last, "make the file") || !strings.Contains(last, "and then") {
		t.Errorf("the conversation did not go on: %s", last)
	}
}

// The real Codex, through its app-server, with a model on this computer.
func TestCodexNativeWorks(t *testing.T) {
	command := os.Getenv("TANDEMESH_TEST_CODEX_CLI")
	if command == "" {
		t.Skip("set TANDEMESH_TEST_CODEX_CLI to the codex command")
	}
	model := scriptmodel.New(t, "echo made > made.txt")
	model.Codex(t)
	worksNatively(t, Config{Command: command, SandboxMode: protocol.SandboxModeWorkspaceWrite}, model)
}

// The real Claude Code, through its stream of JSON lines. Only CI runs it.
func TestClaudeNativeWorks(t *testing.T) {
	command := os.Getenv("TANDEMESH_TEST_CLAUDE_CLI")
	if command == "" {
		t.Skip("set TANDEMESH_TEST_CLAUDE_CLI to the claude command")
	}
	model := scriptmodel.New(t, "echo made > made.txt")
	model.Claude(t)
	worksNatively(t, Config{Command: command}, model)
}
