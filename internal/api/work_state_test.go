package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestWorkSnapshotScoped(t *testing.T) {
	s, db, _, _ := attentionServer(t)
	ctx := t.Context()
	for _, id := range []string{"a", "b"} {
		if err := db.CreateConversation(ctx, &domain.Conversation{ID: id, WorkspaceID: id, HostID: id, Status: "active", Transport: "acp"}); err != nil {
			t.Fatal(err)
		}
		s.live.register(&liveHost{id: id, conversationID: id})
		s.live.bindConversation(id, id)
		for range 2 {
			s.persistLiveFrame(id, []byte(`{"type":"permission-request","payload":{"request_id":"1","summary":"private"}}`))
		}
	}
	read := func() attentionSnapshot {
		t.Helper()
		snap, err := s.workSnapshot(ctx, []string{"a"}, []*domain.AttentionItem{{Attention: domain.Attention{Reason: "terminal", Since: time.Now().Add(-time.Hour)}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(snap.Work) != 1 || snap.Work[0].ID != "a" {
			t.Fatalf("scope %+v", snap)
		}
		return snap
	}
	snap := read()
	if len(snap.Items) != 1 || snap.Items[0].ConversationID != "a" || snap.Work[0].State != "waiting" {
		t.Fatalf("waiting %+v", snap)
	}
	data, err := json.Marshal(snap)
	if err != nil || strings.Contains(string(data), "private") {
		t.Fatalf("content leaked %s %v", data, err)
	}
	s.live.answer("a", "1")
	if len(read().Items) != 0 {
		t.Fatal("resolved item retained")
	}
	if err := db.EnqueueDirect(ctx, "a", "q", "private"); err != nil {
		t.Fatal(err)
	}
	if err := db.MoveDirectInput(ctx, "a", "q", "queued", "failed"); err != nil {
		t.Fatal(err)
	}
	snap = read()
	if len(snap.Items) != 1 || snap.Items[0].Reason != "paused" {
		t.Fatal(snap)
	}
	pause := snap.Items[0].Since
	if pause.IsZero() {
		t.Fatal("queue pause has no timestamp")
	}
	// Cross the millisecond precision of conversation writes.
	time.Sleep(2 * time.Millisecond)
	if err := db.AppendConversationMessage(ctx, &domain.ConversationMessage{ID: "late", ConversationID: "a", Role: "system", Kind: "text", Text: "later", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	next := read()
	if !next.Items[0].Since.Equal(pause) || !next.Work[0].UpdatedAt.Equal(pause) {
		t.Fatal("transcript changed the queue timestamp")
	}

}
func TestWorkExpiredReport(t *testing.T) {
	now := time.Now()
	term := &domain.TerminalSession{ProgramStatus: []domain.ProgramStatus{{State: "blocked", UpdatedAt: now}}}
	if w := terminalWork(term, true, now); w.State != "input" || w.Stale {
		t.Fatal(w)
	}
	if w := terminalWork(term, false, now.Add(time.Hour)); w.State != "unknown" || !w.Stale || w.Online {
		t.Fatal(w)
	}
}

func TestWorkSnapshotKeepsReviewsLast(t *testing.T) {
	s, _, _, _ := attentionServer(t)
	now := time.Now()
	item := func(reason string, age time.Duration) *domain.AttentionItem {
		return &domain.AttentionItem{Attention: domain.Attention{Reason: reason, Ref: reason, Since: now.Add(-age)}}
	}
	snap, err := s.workSnapshot(t.Context(), []string{"a"}, []*domain.AttentionItem{
		item(domain.AttentionReview, 48*time.Hour), item(domain.AttentionQuestion, time.Minute), item(domain.AttentionApproval, time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range snap.Items {
		got = append(got, it.Reason)
	}
	if strings.Join(got, " ") != "approval question review" {
		t.Fatalf("order %v", got)
	}
}
