package scheduler

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// A busy machine stays busy however many finished runs came before: the
// tick must count every active run, not the oldest few hundred.
func TestTickCountsActiveRunsBehindHistory(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "tick.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "mch_1", Name: "one", Status: "online", Agents: []string{"claude"}, Concurrency: 1, LastSeen: now}); err != nil {
		t.Fatal(err)
	}
	for i := range 600 {
		if err := st.CreateRun(ctx, &domain.Run{ID: fmt.Sprintf("run_old_%03d", i), AgentID: "claude", Status: domain.RunSucceeded, CreatedAt: now.Add(-time.Hour + time.Duration(i)*time.Millisecond)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_busy", AgentID: "claude", CreatedAt: now.Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.AssignRun(ctx, "run_busy", "mch_1", now.Add(time.Hour)); err != nil || !ok {
		t.Fatalf("assign busy run: %v %v", ok, err)
	}
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_next", AgentID: "claude", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}

	New(st, nil, time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil))).Tick(ctx)

	next, err := st.GetRun(ctx, "run_next")
	if err != nil {
		t.Fatal(err)
	}
	if next.Status != domain.RunQueued {
		t.Fatalf("run_next is %s on %q; the only machine was already busy", next.Status, next.MachineID)
	}
}
