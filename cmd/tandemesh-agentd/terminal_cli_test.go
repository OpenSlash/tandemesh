package main

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestTerminalCLIIsReportedOnceAndClearedLate(t *testing.T) {
	c := terminalCLIs{told: map[string]string{}, missed: map[string]int{}}
	one := &domain.TerminalCLI{Agent: "codex"}
	two := &domain.TerminalCLI{Agent: "codex", SessionID: "s"}
	for i, step := range []struct {
		seen *domain.TerminalCLI
		want bool
	}{
		{one, true}, {one, false}, {two, true},
		{nil, false}, {nil, false}, {two, false}, // back before it was missed for long
		{nil, false}, {nil, false}, {nil, true}, {nil, false},
		{one, true},
	} {
		if got := c.changed("t", step.seen); got != step.want {
			t.Fatalf("step %d: %v, want %v", i, got, step.want)
		}
	}
}

func TestShellIDCarriesTheStart(t *testing.T) {
	two := 2
	reopened := terminalLease{ID: "term_1", Starts: &two}
	if got := terminalURL("http://plane/", reopened.shellID(), "state"); got != "http://plane/api/v1/agentd/terminals/term_1/state?starts=2" {
		t.Error(got)
	}
	back, old := leaseOf(reopened.shellID()), leaseOf("term_1")
	if back.ID != "term_1" || back.Starts == nil || *back.Starts != 2 || old.ID != "term_1" || old.Starts != nil {
		t.Errorf("%+v, %+v", back, old)
	}
	if !back.newerThan(old) || old.newerThan(back) || back.newerThan(reopened) {
		t.Error("starts are out of order")
	}
}
