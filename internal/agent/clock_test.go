package agent

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestWorkClockStandsStillWhileHeld(t *testing.T) {
	stopped := make(chan struct{})
	clock := newWorkClock(200*time.Millisecond, func() { close(stopped) })
	first, second := clock.hold(), clock.hold()
	first()
	select {
	case <-stopped:
		t.Fatal("the clock ran while something still waited on a person")
	case <-time.After(500 * time.Millisecond):
	}
	second()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the clock did not go on after the answer")
	}
}

func TestWaitOnPeopleHoldsApprovalsAndQuestions(t *testing.T) {
	held := 0
	spec := waitOnPeople(Spec{
		Ask:     func(context.Context, string, []string) (string, error) { return "", checkHeld(t, held) },
		Approve: func(context.Context, string, string, string) (bool, error) { return true, checkHeld(t, held) },
	}, func() func() { held++; return func() { held-- } })
	if _, err := spec.Ask(t.Context(), "which?", nil); err != nil {
		t.Error(err)
	}
	if _, err := spec.Approve(t.Context(), "Bash", "ls", "low"); err != nil {
		t.Error(err)
	}
	if held != 0 {
		t.Errorf("held = %d after both were answered", held)
	}
}

func checkHeld(t *testing.T, held int) error {
	t.Helper()
	if held != 1 {
		t.Errorf("held = %d while waiting", held)
	}
	return nil
}

// Codex goes on without an answer when a hook runs out of time, so the hook
// has to outlast every approval.
func TestCodexHookOutlastsApprovals(t *testing.T) {
	if hook := time.Duration(codexHookTimeout) * time.Second; hook <= domain.ApprovalTTL {
		t.Errorf("the hook gives up after %s, an approval after %s", hook, domain.ApprovalTTL)
	}
}

func TestACPEndsATurnThatWorksTooLong(t *testing.T) {
	runner := NewACP(ACPConfig{
		Command: os.Args[0],
		Args:    []string{"-test.run=TestACPHelperProcess"},
		Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_HANG=1"},
		Timeout: 2 * time.Second,
	})
	res, err := runner.Run(t.Context(), Spec{RunID: "run_long", Prompt: "hello", Workdir: t.TempDir()}, func(Event) {})
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != "E_AGENT_TIMEOUT" || !strings.Contains(res.Message, "2s") {
		t.Errorf("result = %+v", res)
	}
}
