package store

import (
	"context"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// A state write still being sent counts for webhooks, which can arrive
// before it is recorded as done; sync only trusts writes that finished, and
// a write that failed counts for neither.
func TestWrittenStateCountsWritesUnderWay(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	work := domain.WorkRef{Provider: "plane", Instance: "acme/p1", Type: "issue", ID: "42"}
	read := func(sending bool) string {
		t.Helper()
		state, _, err := s.WrittenState(ctx, work.Provider, work.Instance, work.ID, sending)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	w := &domain.Writeback{ID: "wb_1", RunID: "status:1", Provider: "plane", Action: "transition", Work: work, URL: "state_doing", NextAt: time.Now()}
	if err := s.EnqueueWriteback(ctx, w); err != nil {
		t.Fatal(err)
	}
	if got := read(false); got != "" {
		t.Fatalf("sync trusted a write under way: %q", got)
	}
	if got := read(true); got != "state_doing" {
		t.Fatalf("a webhook missed the write under way: %q", got)
	}
	if err := s.FailWriteback(ctx, w.ID, 1, time.Now().Add(time.Minute), "boom", false); err != nil {
		t.Fatal(err)
	}
	if got := read(true); got != "" {
		t.Fatalf("a failed write counted: %q", got)
	}
	if err := s.CompleteWriteback(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	if got := read(false); got != "state_doing" {
		t.Fatalf("sync missed a finished write: %q", got)
	}
}
