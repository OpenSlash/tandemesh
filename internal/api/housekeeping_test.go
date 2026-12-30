package api

import (
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// Merging must not show: every page reads the same before and after.
func TestMergedFragmentsReadTheSame(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if _, err := st.DB().ExecContext(ctx, `INSERT INTO agent_sessions (id, workspace_id, created_at_ms, updated_at_ms) VALUES ('ses_1', 'ws_default', 0, 0)`); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_1", WorkspaceID: "ws_default", Status: domain.RunQueued, SessionID: "ses_1",
		Work: domain.WorkRef{Provider: "manual", Instance: "test", Type: "task", ID: "1"}, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().ExecContext(ctx, `UPDATE runs SET status = ?, session_id = 'ses_1', ended_at_ms = 1 WHERE id = 'run_1'`, domain.RunFailed); err != nil {
		t.Fatal(err)
	}
	add := func(typ string, payload map[string]any) {
		if _, err := st.AppendEvent(ctx, "run_1", typ, payload); err != nil {
			t.Fatal(err)
		}
		block := aggregateEvent(domain.Event{Type: typ, Payload: payload})
		if block == nil || typ == "agent.message.complete" {
			return
		}
		if _, err := st.AppendSessionMessage(ctx, &domain.SessionMessage{SessionID: "ses_1", RunID: "run_1", Role: "assistant", Kind: block.Kind, Text: block.Text}); err != nil {
			t.Fatal(err)
		}
	}
	for turn := range 3 {
		for range 20 {
			add("agent.message", map[string]any{"text": "hm\n", "role": "thought", "chunk": true})
		}
		for part, id := range []string{"a", "b"} {
			for i := range 20 {
				add("agent.message", map[string]any{"text": fmt.Sprintf("- %d\n", i), "chunk": true, "messageId": fmt.Sprint(id, turn)})
			}
			add("tool.call", map[string]any{"name": "ls", "toolCallId": fmt.Sprint(turn, part)})
		}
		if turn == 0 {
			add("agent.message.complete", map[string]any{"text": "whole", "role": "assistant"})
		}
	}
	for _, text := range []string{"API Error: ", "500 internal"} {
		add("agent.message", map[string]any{"text": text, "chunk": true, "messageId": "fail"})
	}
	add("agent.message", map[string]any{"text": "prompt finished: error"})
	add("run.finished", map[string]any{"status": "failed"})

	read := func(path string) string {
		resp, err := http.Get(ts.URL + "/api/v1" + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s = %d %s err=%v", path, resp.StatusCode, body, err)
		}
		return string(body)
	}
	paths := []string{"/runs/run_1/timeline", "/runs/run_1/transcript?limit=500", "/sessions/ses_1/messages", "/sessions/ses_1/messages?limit=3"}
	before := map[string]string{}
	for _, path := range paths {
		before[path] = read(path)
	}
	saved, err := st.MergeRunFragments(ctx, "run_1")
	if err != nil || saved == 0 {
		t.Fatalf("saved = %d err=%v", saved, err)
	}
	for _, path := range paths {
		if after := read(path); after != before[path] {
			t.Errorf("%s changed\nbefore %s\nafter  %s", path, before[path], after)
		}
	}
}
