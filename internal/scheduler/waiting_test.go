package scheduler

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func TestWaitingFor(t *testing.T) {
	later := time.Now().Add(time.Minute)
	for name, tc := range map[string]struct {
		pinned  string
		backend string
		run     domain.Run
		busy    string
		want    *domain.RunWait
	}{
		"its machine is offline":       {pinned: "away", backend: "codex", run: domain.Run{Status: domain.RunQueued}, want: &domain.RunWait{Reason: "offline", Machine: "Away", Runtime: "codex"}},
		"before anything is sent":      {pinned: "away", backend: "codex", run: domain.Run{Status: domain.RunSucceeded}, want: &domain.RunWait{Reason: "offline", Machine: "Away", Runtime: "codex"}},
		"its machine lacks the agent":  {pinned: "here", backend: "gemini", run: domain.Run{Status: domain.RunQueued}, want: &domain.RunWait{Reason: "runtime", Machine: "Here", Runtime: "gemini"}},
		"no machine online has it":     {backend: "gemini", run: domain.Run{Status: domain.RunQueued}, want: &domain.RunWait{Reason: "runtime", Runtime: "gemini"}},
		"its machine is busy":          {pinned: "here", backend: "codex", busy: "here", run: domain.Run{Status: domain.RunQueued}, want: &domain.RunWait{Reason: "busy", Machine: "Here"}},
		"every machine is busy":        {backend: "codex", busy: "here", run: domain.Run{Status: domain.RunQueued}, want: &domain.RunWait{Reason: "busy"}},
		"busy matters once it is sent": {pinned: "here", backend: "codex", busy: "here", run: domain.Run{Status: domain.RunSucceeded}},
		"a machine is free":            {backend: "codex", run: domain.Run{Status: domain.RunQueued}},
		"it waits for its next try":    {pinned: "away", backend: "codex", run: domain.Run{Status: domain.RunQueued, RetryAt: &later}},
	} {
		t.Run(name, func(t *testing.T) {
			st, ctx, now := waitStore(t), t.Context(), time.Now().UTC()
			for _, m := range []*domain.Machine{
				{ID: "here", Name: "Here", Status: "online", Concurrency: 1, Agents: []string{"codex"}, LastSeen: now},
				{ID: "away", Name: "Away", Status: "offline", Concurrency: 1, Agents: []string{"codex"}, LastSeen: now.Add(-time.Hour)},
			} {
				if err := st.UpsertMachine(ctx, m); err != nil {
					t.Fatal(err)
				}
			}
			if err := st.UpsertAgent(ctx, &domain.Agent{ID: "ag", WorkspaceID: "ws_default", Name: "Dev", Backend: tc.backend, MachineID: tc.pinned, SessionMode: "off", CreatedAt: now, UpdatedAt: now}); err != nil {
				t.Fatal(err)
			}
			if tc.busy != "" {
				other := &domain.Run{ID: "other", WorkspaceID: "ws_default", AgentID: "x", Status: domain.RunQueued, CreatedAt: now}
				if err := st.CreateRun(ctx, other); err != nil {
					t.Fatal(err)
				}
				if _, ok, err := st.AssignRun(ctx, other.ID, tc.busy, now.Add(time.Minute)); err != nil || !ok {
					t.Fatalf("assign: %v %v", ok, err)
				}
			}
			tc.run.AgentID = "ag"
			got, err := WaitingFor(ctx, st, &tc.run)
			if err != nil {
				t.Fatal(err)
			}
			if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func waitStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "wait.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	return st
}
