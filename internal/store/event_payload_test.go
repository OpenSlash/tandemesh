package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestEventPayloadQueries(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	run := &domain.Run{
		ID:        "run_payload",
		Work:      domain.WorkRef{Provider: "manual", Instance: "test", Type: "task", ID: "1"},
		Status:    domain.RunQueued,
		CreatedAt: time.Now().UTC(),
	}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatalf("create: %v", err)
	}
	checkEventPayloads(t, st, run.ID)
}

// checkEventPayloads covers the queries that read inside a payload, which
// SQLite and Postgres write differently. It runs against both.
func checkEventPayloads(t *testing.T, st *Store, runID string) {
	t.Helper()
	ctx := context.Background()
	add := func(kind string, payload map[string]any) {
		t.Helper()
		if _, err := st.AppendEvent(ctx, runID, kind, payload); err != nil {
			t.Fatalf("append %s: %v", kind, err)
		}
	}
	diff := "+binary \x00 line\n"
	add("agent.message", map[string]any{"chunk": true, "messageId": "m0", "text": "early "})
	add("agent.message.complete", map[string]any{"role": "assistant", "text": "early"})
	add("agent.message", map[string]any{"chunk": true, "messageId": "m1", "text": "all "})
	add("agent.message", map[string]any{"chunk": true, "messageId": "m1", "text": "done"})
	add("agent.message", map[string]any{"chunk": true, "messageId": "m2", "role": "thought", "text": "hm"})
	add("workspace.diff", map[string]any{"diff": diff})

	diffs, err := st.RunDiffs(ctx, []string{runID})
	if err != nil || diffs[runID] != diff {
		t.Errorf("diffs = %q err=%v", diffs, err)
	}
	text, err := st.StreamedMessageBefore(ctx, runID, 1000)
	if err != nil || text != "all done" {
		t.Errorf("streamed message = %q err=%v", text, err)
	}
	events, err := st.ListTranscriptEvents(ctx, runID, 0, 100)
	if err != nil {
		t.Fatalf("transcript: %v", err)
	}
	var texts []string
	for _, e := range events {
		if e.Type == "agent.message" {
			texts = append(texts, e.Payload["text"].(string))
		}
	}
	if len(texts) != 3 || texts[0] != "all " {
		t.Errorf("transcript keeps %q, want only the pieces after the last whole message", texts)
	}
}
