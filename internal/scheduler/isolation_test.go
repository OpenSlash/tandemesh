package scheduler

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// host is an online machine with Codex; can is nil for one too old to say.
func host(t *testing.T, st *store.Store, id string, can *bool, why string) {
	t.Helper()
	if err := st.UpsertMachine(context.Background(), &domain.Machine{
		ID: id, Name: id, Status: "online", Concurrency: 1, LastSeen: time.Now(), Agents: []string{"codex"},
		RuntimeDetails: []domain.RuntimeStatus{{ID: "codex", Status: domain.RuntimeReady, CanIsolate: can, IsolationError: why}},
	}); err != nil {
		t.Fatal(err)
	}
}

func isolatedWorkspace(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()
	st := resumeStore(t)
	if err := st.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_1", Name: "One", Slug: "one"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetWorkspaceIsolation(ctx, "ws_1", &domain.Isolation{Domains: []string{"registry.npmjs.org"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_1", WorkspaceID: "ws_1", AgentID: "codex"}); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestIsolatedRunGoesOnlyToAMachineThatCan(t *testing.T) {
	st := isolatedWorkspace(t)
	yes := true
	host(t, st, "mch_a_old", nil, "")
	host(t, st, "mch_b_new", &yes, "")
	New(st, nil, time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil))).Tick(context.Background())
	if r := getRun(t, st, "run_1"); r.MachineID != "mch_b_new" {
		t.Fatalf("on %q, %s", r.MachineID, r.Status)
	}
}

func TestIsolatedRunFailsWhenNoMachineCan(t *testing.T) {
	no := false
	for name, c := range map[string]struct {
		can  *bool
		why  string
		want string
	}{
		"too old":     {nil, "", "agentd"},
		"no reason":   {&no, "", "did not say"},
		"without key": {&no, "needs an API key", "needs an API key"},
	} {
		t.Run(name, func(t *testing.T) {
			st := isolatedWorkspace(t)
			host(t, st, "mch_a", c.can, c.why)
			s := New(st, nil, time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil)))
			var told []store.Requeued
			s.onRequeued = func(_ context.Context, runs []store.Requeued) { told = append(told, runs...) }
			s.Tick(context.Background())
			r := getRun(t, st, "run_1")
			if r.Status != domain.RunFailed || r.ErrorCode != agent.CodeIsolation || !strings.Contains(r.ErrorMessage, c.want) || len(told) != 1 {
				t.Fatalf("%s %s %q, told %d", r.Status, r.ErrorCode, r.ErrorMessage, len(told))
			}
		})
	}
}

func TestIsolatedRunWaitsForAMachineThatIsAway(t *testing.T) {
	st := isolatedWorkspace(t)
	yes := true
	host(t, st, "mch_old", nil, "")
	host(t, st, "mch_new", &yes, "")
	if err := st.SetMachineStatus(context.Background(), "mch_new", "offline"); err != nil {
		t.Fatal(err)
	}
	New(st, nil, time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil))).Tick(context.Background())
	if r := getRun(t, st, "run_1"); r.Status != domain.RunQueued {
		t.Fatalf("%s %s", r.Status, r.ErrorMessage)
	}
}

func TestAssistantIsNotIsolated(t *testing.T) {
	ctx := context.Background()
	st := isolatedWorkspace(t)
	if err := st.UpsertAgent(ctx, &domain.Agent{ID: "agt_1", WorkspaceID: "ws_1", Name: "A", Backend: "codex", Role: assistant.Role}); err != nil {
		t.Fatal(err)
	}
	if got, err := IsolationFor(ctx, st, &domain.Run{WorkspaceID: "ws_1", AgentID: "agt_1"}); err != nil || got != nil {
		t.Fatalf("%v %v", got, err)
	}
	if got, err := IsolationFor(ctx, st, &domain.Run{WorkspaceID: "ws_1"}); err != nil || got == nil {
		t.Fatalf("%v %v", got, err)
	}
}

func TestRunOfAGuestWhoseAccessEndedIsRefused(t *testing.T) {
	st := isolatedWorkspace(t)
	yes := true
	host(t, st, "mch_a", &yes, "")
	if err := st.CreateRun(context.Background(), &domain.Run{ID: "run_guest", WorkspaceID: "ws_1", AgentID: "codex", CreatedBy: domain.GuestActor("gone")}); err != nil {
		t.Fatal(err)
	}
	New(st, nil, time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil))).Tick(context.Background())
	if r := getRun(t, st, "run_guest"); r.Status != domain.RunFailed || r.ErrorCode != domain.CodeGuest {
		t.Fatalf("%s %s %s", r.Status, r.ErrorCode, r.ErrorMessage)
	}
}
