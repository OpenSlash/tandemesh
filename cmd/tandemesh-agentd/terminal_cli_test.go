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
