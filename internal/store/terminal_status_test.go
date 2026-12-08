package store

import (
	"context"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func states(t *testing.T, s *Store, terminalID string) map[string]domain.ProgramStatus {
	t.Helper()
	all, err := s.ProgramStatus(context.Background(), terminalID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]domain.ProgramStatus{}
	for _, r := range all[terminalID] {
		out[r.ID] = r
	}
	return out
}

func TestSetProgramStatusReplacesAndClears(t *testing.T) {
	s, ctx := testStore(t), context.Background()
	for _, r := range []domain.ProgramStatus{
		{State: "working", App: "claude-code", Msg: "reading"},
		{ID: "build", State: "working"},
		{ID: "build/test", State: "blocked", Kind: "question"},
		{ID: "lint", State: "done"},
	} {
		if _, err := s.SetProgramStatus(ctx, "term_1", r); err != nil {
			t.Fatal(err)
		}
	}
	got := states(t, s, "term_1")
	if len(got) != 4 || got["build/test"].App != "claude-code" {
		t.Fatalf("records = %+v", got)
	}

	prev, err := s.SetProgramStatus(ctx, "term_1", domain.ProgramStatus{State: "idle"})
	if err != nil || prev != "working" {
		t.Fatalf("prev = %q, err = %v", prev, err)
	}
	if r := states(t, s, "term_1")[""]; r.Msg != "" || r.App != "" {
		t.Errorf("report did not replace the record: %+v", r)
	}

	if _, err := s.SetProgramStatus(ctx, "term_1", domain.ProgramStatus{ID: "build", State: "clear"}); err != nil {
		t.Fatal(err)
	}
	if got := states(t, s, "term_1"); len(got) != 2 {
		t.Fatalf("clear kept children: %+v", got)
	}
	if _, err := s.SetProgramStatus(ctx, "term_1", domain.ProgramStatus{State: "clear"}); err != nil {
		t.Fatal(err)
	}
	if got := states(t, s, "term_1"); len(got) != 0 {
		t.Fatalf("clear without id kept %+v", got)
	}
}

func TestSetProgramStatusKeepsTheNewestRecords(t *testing.T) {
	s, ctx := testStore(t), context.Background()
	for i := 0; i < maxTerminalStatus+5; i++ {
		r := domain.ProgramStatus{ID: "r" + string(rune('a'+i%26)) + string(rune('a'+i/26)), State: "working"}
		if _, err := s.SetProgramStatus(ctx, "term_1", r); err != nil {
			t.Fatal(err)
		}
	}
	if got := states(t, s, "term_1"); len(got) != maxTerminalStatus {
		t.Fatalf("kept %d records", len(got))
	}
}

func TestClearProgramStates(t *testing.T) {
	s, ctx := testStore(t), context.Background()
	for id, st := range map[string]string{"a": "working", "b": "blocked", "c": "done", "d": "error", "e": "idle"} {
		if _, err := s.SetProgramStatus(ctx, "term_1", domain.ProgramStatus{ID: id, State: st}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ClearProgramStates(ctx, "term_1", "working", "blocked"); err != nil {
		t.Fatal(err)
	}
	got := states(t, s, "term_1")
	if _, ok := got["a"]; ok || len(got) != 3 {
		t.Fatalf("records = %+v", got)
	}
}

func TestBlockedTerminalNeedsAttention(t *testing.T) {
	s, ctx := testStore(t), context.Background()
	term := &domain.TerminalSession{WorkspaceID: "ws_default", Shell: "zsh", Status: "running"}
	if err := s.CreateTerminalSession(ctx, term); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTerminalStatus(ctx, term.ID, "running", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetProgramStatus(ctx, term.ID, domain.ProgramStatus{State: "blocked", Kind: "permission", App: "claude-code", Msg: "Run tests?"}); err != nil {
		t.Fatal(err)
	}
	items, err := s.ListAttention(ctx, []string{"ws_default"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Reason != domain.AttentionTerminal || items[0].TerminalID != term.ID ||
		items[0].Kind != "permission" || items[0].Title != "Run tests?" {
		t.Fatalf("items = %+v", items)
	}
	if err := s.SetTerminalStatus(ctx, term.ID, "exited", nil); err != nil {
		t.Fatal(err)
	}
	if items, _ := s.ListAttention(ctx, []string{"ws_default"}); len(items) != 0 {
		t.Fatalf("an exited terminal still needs attention: %+v", items)
	}
}
