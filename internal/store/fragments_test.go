package store

import (
	"context"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func fragmentRun(t *testing.T, st *Store, id string, status domain.RunStatus, ended time.Time) {
	t.Helper()
	ctx := context.Background()
	if err := st.CreateRun(ctx, &domain.Run{ID: id, Work: domain.WorkRef{Provider: "manual", Instance: "test", Type: "task", ID: id},
		Status: domain.RunQueued, SessionID: "ses_1", CreatedAt: ended.Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().ExecContext(ctx, `UPDATE runs SET status = ?, session_id = 'ses_1', ended_at_ms = ? WHERE id = ?`, status, ms(ended), id); err != nil {
		t.Fatal(err)
	}
}

func piece(id, text string) map[string]any {
	return map[string]any{"text": text, "chunk": true, "messageId": id}
}

func TestMergeEventFragments(t *testing.T) {
	ctx := context.Background()
	st := openDeliveryStore(t)
	fragmentRun(t, st, "run_1", domain.RunSucceeded, time.Now())
	add := func(typ string, payload map[string]any) {
		if _, err := st.AppendEvent(ctx, "run_1", typ, payload); err != nil {
			t.Fatal(err)
		}
	}
	add("agent.message", piece("a", "one "))  // 1
	add("agent.message", piece("a", "\n"))    // 2
	add("agent.message", piece("a", "<two>")) // 3
	add("agent.message", piece("b", "x"))     // 4
	add("agent.message", piece("b", "y"))     // 5
	add("tool.call", map[string]any{"name": "ls"})
	add("agent.message", piece("b", "z")) // 7: the tool call separates it
	add("agent.message", map[string]any{"text": "prompt finished: end_turn"})
	add("agent.message", piece("c", "p")) // 9
	add("agent.message", piece("c", "q")) // 10: last, its number must stay taken

	saved, err := st.MergeRunFragments(ctx, "run_1")
	if err != nil || saved != 3 {
		t.Fatalf("saved = %d err=%v, want 3", saved, err)
	}
	events, err := st.ListEvents(ctx, "run_1", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		seq  int
		text string
	}{{1, "one \n<two>"}, {4, "xy"}, {6, ""}, {7, "z"}, {8, "prompt finished: end_turn"}, {9, "p"}, {10, "q"}}
	if len(events) != len(want) {
		t.Fatalf("events = %+v", events)
	}
	for i, w := range want {
		if text, _ := events[i].Payload["text"].(string); events[i].Seq != w.seq || text != w.text {
			t.Errorf("event %d = %d %q, want %d %q", i, events[i].Seq, text, w.seq, w.text)
		}
	}
	if next, err := st.AppendEvent(ctx, "run_1", "run.note", nil); err != nil || next.Seq != 11 {
		t.Fatalf("next seq = %d err=%v, want 11", next.Seq, err)
	}
}

func TestMergeLeavesReplyThatLooksLikeStatus(t *testing.T) {
	ctx := context.Background()
	st := openDeliveryStore(t)
	fragmentRun(t, st, "run_1", domain.RunSucceeded, time.Now())
	for _, text := range []string{"prompt ", "finished: normal reply"} {
		if _, err := st.AppendEvent(ctx, "run_1", "agent.message", piece("a", text)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.AppendEvent(ctx, "run_1", "run.finished", nil); err != nil {
		t.Fatal(err)
	}
	if saved, err := st.MergeRunFragments(ctx, "run_1"); err != nil || saved != 0 {
		t.Fatalf("saved = %d err=%v, want 0", saved, err)
	}
}

func TestMergeMessageFragments(t *testing.T) {
	ctx := context.Background()
	st := openDeliveryStore(t)
	fragmentRun(t, st, "run_1", domain.RunSucceeded, time.Now())
	at := time.UnixMilli(1_000_000)
	for i, m := range []domain.SessionMessage{
		{ID: "m1", RunID: "run_1", Role: "assistant", Kind: "message.chunk", Text: "a"},
		{ID: "m2", RunID: "run_1", Role: "assistant", Kind: "message.chunk", Text: "b"},
		{ID: "m3", RunID: "run_1", Role: "assistant", Kind: "thought", Text: "c"},
		{ID: "m4", RunID: "run_2", Role: "assistant", Kind: "thought", Text: "other"},
		{ID: "m5", RunID: "run_1", Role: "assistant", Kind: "thought", Text: "d"},
	} {
		m.SessionID, m.CreatedAt = "ses_1", at.Add(time.Duration(i)*time.Second)
		if _, err := st.AppendSessionMessage(ctx, &m); err != nil {
			t.Fatal(err)
		}
	}
	if saved, err := st.MergeRunFragments(ctx, "run_1"); err != nil || saved != 1 {
		t.Fatalf("saved = %d err=%v, want 1", saved, err)
	}
	got, err := st.ListSessionMessagesAfter(ctx, "ses_1", "", 10)
	if err != nil || len(got) != 4 {
		t.Fatalf("messages = %+v err=%v", got, err)
	}
	if got[0].ID != "m1" || got[0].Text != "ab" || !got[0].CreatedAt.Equal(at.Add(time.Second)) {
		t.Fatalf("merged = %+v", got[0])
	}
}

func TestListRunsWithFragments(t *testing.T) {
	ctx := context.Background()
	st := openDeliveryStore(t)
	now := time.Now()
	fragmentRun(t, st, "old", domain.RunFailed, now.Add(-48*time.Hour))
	fragmentRun(t, st, "recent", domain.RunSucceeded, now.Add(-time.Hour))
	fragmentRun(t, st, "running", domain.RunRunning, now.Add(-48*time.Hour))
	list := func() []string {
		ids, err := st.ListRunsWithFragments(ctx, now.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	if ids := list(); len(ids) != 1 || ids[0] != "old" {
		t.Fatalf("runs = %v, want [old]", ids)
	}
	if _, err := st.MergeRunFragments(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	if ids := list(); len(ids) != 0 {
		t.Fatalf("a merged run is listed again: %v", ids)
	}
}
