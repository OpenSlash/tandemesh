package live

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/agent-bridge/protocol"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

func snapshots(b *Bridge) []domain.DirectActivity {
	var out []domain.DirectActivity
	for _, m := range b.History() {
		if m.Type == "activity" {
			out = append(out, m.Payload.(domain.DirectActivity))
		}
	}
	return out
}
func TestDirectActivityNative(t *testing.T) {
	b := New(Config{Transport: "native"}, nil)
	for _, data := range []string{
		`{"type":"content_block_start","content_block":{"type":"tool_use","name":"Bash","id":"a"}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"a","name":"Bash"},{"type":"tool_use","id":"b","name":"Read"}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"b","is_error":true},{"type":"tool_result","tool_use_id":"a","content":"passed"}]}}`,
	} {
		if err := b.broadcast(protocol.Message{Type: "text", Payload: protocol.TextPayload{Data: data}}); err != nil {
			t.Fatal(err)
		}
	}
	a := snapshots(b)
	if len(a) != 4 || a[0].ID != a[3].ID || a[3].Status != "returned" || a[1].ID != a[2].ID || a[2].Status != "failed" {
		t.Fatalf("events=%+v", a)
	}
}
func TestDirectActivityNoTextInference(t *testing.T) {
	for _, transport := range []string{"acp", "pty"} {
		b := New(Config{Transport: transport}, nil)
		b.nativeActivity(protocol.Message{Type: "text", Payload: protocol.TextPayload{Data: `{"type":"content_block_start","content_block":{"type":"tool_use","name":"Read","id":"a"}}`}})
		if len(snapshots(b)) != 0 {
			t.Fatal(transport)
		}
	}
}
func TestDirectActivityPlan(t *testing.T) {
	b := New(Config{}, nil)
	for _, status := range []string{"pending", "in_progress"} {
		b.activityUpdate("plan", json.RawMessage(`{"entries":[{"content":"Check","status":"`+status+`"}]}`))
	}
	b.nativeActivity(protocol.Message{Type: "turn-end"})
	b.activityUpdate("turn/plan/updated", json.RawMessage(`{"plan":[{"step":"Verify","status":"inProgress"}]}`))
	if b.activityUpdate("plan", json.RawMessage(`{"entries":[{"content":"`+strings.Repeat("x", 513)+`"}]}`)) {
		t.Fatal("oversized plan")
	}
	a := snapshots(b)
	if len(a) != 3 || a[0].ID != a[1].ID || a[1].Revision != 2 || a[2].ID == a[1].ID || a[2].Steps[0].Status != "started" {
		t.Fatalf("events=%+v", a)
	}
}
func TestDirectActivityCommands(t *testing.T) {
	for _, tc := range []struct{ command, kind, status, code string }{
		{"go test ./...", "test", "failed", `,"exitCode":1`}, {"pnpm test", "test", "completed", `,"exitCode":0`}, {"pytest", "test", "returned", ""}, {"echo go test", "tool", "completed", ""}, {"go test && echo done", "tool", "completed", ""},
	} {
		t.Run(tc.command, func(t *testing.T) {
			b := New(Config{}, nil)
			b.activityUpdate("item/completed", json.RawMessage(`{"item":{"type":"commandExecution","id":"a","command":"`+tc.command+`","status":"completed"`+tc.code+`}}`))
			a := snapshots(b)
			if len(a) != 1 || a[0].Status != tc.status || a[0].Kind != tc.kind {
				t.Fatalf("events=%+v", a)
			}
		})
	}
}
func TestDirectActivityACP(t *testing.T) {
	b := New(Config{Transport: "acp"}, nil)
	b.activityUpdate("tool_call", json.RawMessage(`{"toolCallId":"a","title":"Read file","status":"pending"}`))
	b.activityUpdate("tool_call_update", json.RawMessage(`{"toolCallId":"a","status":"completed"}`))
	a := snapshots(b)
	if len(a) != 2 || a[1].Title != "Read file" || a[0].ID != a[1].ID || a[1].Status != "completed" {
		t.Fatalf("events=%+v", a)
	}
}

// Only the test binary is started. The same handshake verifies both the
// released bridge's fallback and an embedding with notification support.
func TestDirectActivityPipe(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TD_ACTIVITY_HELPER", "1")
	b := New(Config{Command: exe, Args: []string{"-test.run=^TestDirectActivityHelper$"}, Transport: "acp", WorkingDir: t.TempDir()}, nil)
	done := make(chan struct{}, 1)
	b.SetExternalSink(func(m protocol.Message) {
		if m.Type == "turn-end" {
			done <- struct{}{}
		}
	})
	if err := b.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Stop(); err != nil {
			t.Error(err)
		}
	})
	if err := b.Input("demo"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("no turn end")
	}
	titles := 0
	for _, m := range b.History() {
		if p, ok := m.Payload.(protocol.TextPayload); ok && p.Data == "[tool] Read" {
			titles++
		}
	}
	a := snapshots(b)
	if _, ok := b.session.(activitySource); ok {
		if len(a) != 3 || a[0].Kind != "plan" || a[1].ID != a[2].ID || a[2].Status != "completed" || titles != 0 {
			t.Fatalf("events=%+v titles=%d", a, titles)
		}
	} else if len(a) != 0 || titles != 1 {
		t.Fatalf("legacy events=%+v titles=%d", a, titles)
	}
}

func TestDirectActivityHelper(t *testing.T) {
	if os.Getenv("TD_ACTIVITY_HELPER") != "1" {
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var request struct {
			ID     json.RawMessage
			Method string
		}
		if err := json.Unmarshal(sc.Bytes(), &request); err != nil {
			t.Fatal(err)
		}
		result := `{}`
		switch request.Method {
		case "initialize":
			result = `{"protocolVersion":1}`
		case "session/new":
			result = `{"sessionId":"s"}`
		case "session/prompt":
			for _, update := range []string{`{"sessionUpdate":"plan","entries":[{"content":"Check","status":"pending"}]}`, `{"sessionUpdate":"tool_call","toolCallId":"t","title":"Read","status":"pending"}`, `{"sessionUpdate":"tool_call_update","toolCallId":"t","status":"completed"}`} {
				fmt.Printf(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":%s}}`+"\n", update)
			}
			result = `{"stopReason":"end_turn"}`
		}
		fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":%s}`+"\n", request.ID, result)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
}
