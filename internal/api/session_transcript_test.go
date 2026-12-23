package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

type transcriptResponse struct {
	Messages []sessionMessage `json:"messages"`
	Before   string           `json:"before"`
	Cursor   string           `json:"cursor"`
}

func TestTranscriptOpensAtTheEndAndPagesBack(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	sess, err := st.CreateAgentSession(ctx, &domain.AgentSession{WorkspaceID: "ws_default", AgentID: "codex", Mode: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC()
	n := 0
	add := func(run, role, kind, text string) string {
		n++
		msg, err := st.AppendSessionMessage(ctx, &domain.SessionMessage{
			SessionID: sess.ID, RunID: run, Role: role, Kind: kind, Text: text, CreatedAt: base.Add(time.Duration(n) * time.Millisecond),
		})
		if err != nil {
			t.Fatal(err)
		}
		return msg.ID
	}
	add("r1", "user", "text", "first question")
	add("r1", "assistant", "message.chunk", "Hel")
	add("r1", "assistant", "message.chunk", "lo")
	add("r2", "user", "text", "second question")
	for i := 0; i < 50; i++ {
		add("r2", "assistant", "message.chunk", "x")
	}
	last := add("r2", "system", "result", "done")

	get := func(query string) transcriptResponse {
		resp, err := http.Get(ts.URL + "/api/v1/sessions/" + sess.ID + "/messages" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out transcriptResponse
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	newest := get("?limit=3")
	if len(newest.Messages) != 3 || newest.Cursor != last {
		t.Fatalf("newest page = %+v", newest)
	}
	if reply := newest.Messages[1]; reply.Kind != "message.chunk" || len(reply.Text) != 50 {
		t.Fatalf("chunks not merged into one block: %+v", reply)
	}
	if newest.Messages[0].Text != "second question" || newest.Before != newest.Messages[0].ID {
		t.Fatalf("page start = %+v before=%q", newest.Messages[0], newest.Before)
	}
	older := get("?limit=3&before=" + newest.Before)
	if len(older.Messages) != 2 || older.Messages[1].Text != "Hello" || older.Before != "" || older.Cursor != "" {
		t.Fatalf("older page = %+v", older)
	}
}

func TestTranscriptMergesAcrossReadBatches(t *testing.T) {
	_, st := newTestServerWithStore(t)
	ctx := t.Context()
	sess, err := st.CreateAgentSession(ctx, &domain.AgentSession{WorkspaceID: "ws_default", AgentID: "codex", Mode: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	add := func(role, kind, text string) {
		if _, err := st.AppendSessionMessage(ctx, &domain.SessionMessage{SessionID: sess.ID, RunID: "r1", Role: role, Kind: kind, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	add("user", "text", "go")
	// One reply longer than a read batch must still come back whole.
	for i := 0; i < transcriptBatch+10; i++ {
		add("assistant", "message.chunk", "x")
	}
	srv := &Server{store: st}
	page, err := srv.loadTranscript(ctx, sess.ID, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Messages) != 1 || len(page.Messages[0].Text) != transcriptBatch+10 || page.Before == "" {
		t.Fatalf("page = %d blocks, %d chars, before=%q", len(page.Messages), len(page.Messages[0].Text), page.Before)
	}
}

// A tool reports that it started and then how it ended; only the end is a
// result, so it sits beside its call rather than alone in the chat.
func TestToolResultsKeepOnlyHowTheToolEnded(t *testing.T) {
	cases := []struct {
		status, output, want string
	}{
		{"in_progress", "", ""},
		{"pending", "", ""},
		{"in_progress", `[{"type":"terminal"}]`, ""},
		{"completed", "", "completed"},
		{"completed", "a.go:1: match", "completed: a.go:1: match"},
		{"failed", "exit 1", "failed: exit 1"},
	}
	for _, c := range cases {
		block := aggregateEvent(domain.Event{Type: "tool.result", Payload: map[string]any{"status": c.status, "output": c.output}})
		got := ""
		if block != nil {
			got = block.Text
		}
		if got != c.want {
			t.Errorf("%s %q = %q, want %q", c.status, c.output, got, c.want)
		}
	}
}

func TestToolCallsAndPlansReachTheSessionTranscript(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	sess, err := st.CreateAgentSession(ctx, &domain.AgentSession{WorkspaceID: "ws_default", AgentID: "codex", Mode: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{WorkspaceID: "ws_default", SessionID: sess.ID, Prompt: "go"}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	srv := &Server{store: st}
	record := func(kind string, payload map[string]any) {
		srv.recordSessionEvent(ctx, run.ID, &domain.Event{Type: kind, Payload: payload})
	}
	record("tool.call", map[string]any{"name": "slow", "toolCallId": "a"})
	record("tool.call", map[string]any{"name": "fast", "toolCallId": "b"})
	record("tool.result", map[string]any{"status": "completed", "output": "2", "toolCallId": "b"})
	record("tool.result", map[string]any{"status": "failed", "output": "1", "toolCallId": "a"})
	record("agent.plan", map[string]any{})
	record("agent.plan", map[string]any{"steps": []any{
		map[string]any{"text": "Read\nthe code", "status": "completed"},
		map[string]any{"text": "Fix it", "status": "in_progress"},
		map[string]any{"text": "Test it", "status": "pending"},
	}})

	resp, err := http.Get(ts.URL + "/api/v1/sessions/" + sess.ID + "/messages")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out transcriptResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	want := []struct{ kind, id, text string }{
		{"tool", "a", "slow"},
		{"tool", "b", "fast"},
		{"result", "b", "completed: 2"},
		{"result", "a", "failed: 1"},
		{"plan", "", "- [x] Read the code\n- [-] Fix it\n- [ ] Test it"},
	}
	if len(out.Messages) != len(want) {
		t.Fatalf("messages = %+v", out.Messages)
	}
	for i, w := range want {
		if m := out.Messages[i]; m.Kind != w.kind || m.ToolCallID != w.id || m.Text != w.text {
			t.Errorf("message %d = %+v, want %+v", i, m, w)
		}
	}
}
