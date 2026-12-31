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

func TestRepeatedInserts(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	checkRepeatedInserts(t, st, "one")
}

// checkRepeatedInserts covers inserts of a row that may exist already, for
// which SQLite has words that Postgres does not know.
func checkRepeatedInserts(t *testing.T, st *Store, key string) {
	t.Helper()
	ctx := context.Background()
	for range 2 {
		if err := st.AddImportItem(ctx, "batch_"+key, "task_"+key, "1"); err != nil {
			t.Fatalf("import item: %v", err)
		}
	}
	items, err := st.ListImportItems(ctx, "batch_"+key)
	if err != nil || len(items) != 1 {
		t.Errorf("import items = %v err=%v, want one", items, err)
	}
	for range 2 {
		if err := st.CreateOAuthNonce(ctx, "nonce_"+key, time.Now().Add(time.Minute)); err != nil {
			t.Fatalf("nonce: %v", err)
		}
	}
	for i, want := range []bool{true, false} {
		if ok, err := st.ConsumeOAuthNonce(ctx, "nonce_"+key); err != nil || ok != want {
			t.Errorf("use %d of the nonce = %v err=%v, want %v", i+1, ok, err, want)
		}
	}
}
