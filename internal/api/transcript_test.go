package api

import (
	"slices"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestAggregateChunkKind(t *testing.T) {
	ev := domain.Event{Type: "agent.message", TS: time.Now(), Payload: map[string]any{"text": "hi", "chunk": true}}
	block := aggregateEvent(ev)
	if block == nil || block.Kind != "message.chunk" {
		t.Fatalf("block = %+v", block)
	}
}

func TestRunTranscriptJoinsStreamedReply(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "fixer", "backend": "codex",
	})
	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{
		"workspaceId": "ws_default", "title": "chat", "agentId": agent.ID,
	})
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "fix it"})
	add := func(kind string, payload map[string]any) {
		t.Helper()
		if _, err := st.AppendEvent(t.Context(), run.ID, kind, payload); err != nil {
			t.Fatal(err)
		}
	}
	for _, text := range []string{"I", "'ll", " look"} {
		add("agent.message", map[string]any{"text": text, "chunk": true})
	}
	add("tool.call", map[string]any{"name": "bash", "args": "ls"})
	add("agent.message", map[string]any{"text": "Done", "chunk": true})

	var got []string
	for _, block := range getJSON[struct {
		Items []transcriptBlock `json:"items"`
	}](t, ts.URL+"/api/v1/runs/"+run.ID+"/transcript").Items {
		got = append(got, block.Kind+": "+block.Text)
	}
	want := []string{"message.chunk: I'll look", "tool: bash ls", "message.chunk: Done"}
	if !slices.Equal(got, want) {
		t.Errorf("transcript = %q, want %q", got, want)
	}
}
