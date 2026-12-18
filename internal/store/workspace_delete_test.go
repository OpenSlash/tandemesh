package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func count(t *testing.T, s *Store, query string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// fillWorkspace gives a workspace a task with a comment and a finished run,
// and an agent of its own.
func fillWorkspace(t *testing.T, s *Store, ws, id string) (taskID, runID string) {
	t.Helper()
	ctx := context.Background()
	task, err := s.EnsureTaskIn(ctx, ws, domain.WorkRef{Provider: "github", Instance: "acme/" + id, Type: "issue", ID: id}, domain.Snapshot{Title: id})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddTaskComment(ctx, &domain.TaskComment{ID: "cmt_" + id, TaskID: task.ID, Author: "me", Body: "hi", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{ID: "run_" + id, WorkspaceID: ws, TaskID: task.ID, AgentID: "agent_" + id, Status: domain.RunSucceeded,
		Work: domain.WorkRef{Provider: "github", Instance: "acme/" + id, Type: "issue", ID: id}}
	if err := s.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AppendEvent(ctx, run.ID, "agent.message", map[string]any{"text": "done"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertAgent(ctx, &domain.Agent{ID: "agent_" + id, WorkspaceID: ws, Name: id}); err != nil {
		t.Fatal(err)
	}
	return task.ID, run.ID
}

func TestStoppingAWorkspace(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_b", Name: "B", Slug: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DisableWorkspace(ctx, DefaultWorkspaceID); !errors.Is(err, ErrWorkspaceKept) {
		t.Fatalf("stopping the default = %v", err)
	}
	if err := s.PurgeWorkspace(ctx, "ws_b"); !errors.Is(err, ErrWorkspaceActive) {
		t.Fatalf("deleting an open workspace = %v", err)
	}
	if err := s.DisableWorkspace(ctx, "ws_b"); err != nil {
		t.Fatal(err)
	}
	open, _ := s.ListWorkspaces(ctx)
	stopped, _ := s.ListDisabledWorkspaces(ctx)
	if len(stopped) != 1 || stopped[0].ID != "ws_b" || stopped[0].DisabledAt == nil {
		t.Fatalf("stopped = %+v", stopped)
	}
	for _, ws := range open {
		if ws.ID == "ws_b" {
			t.Fatal("a stopped workspace is still listed")
		}
	}
	if err := s.EnableWorkspace(ctx, "ws_b"); err != nil {
		t.Fatal(err)
	}
	if ws, _ := s.GetWorkspace(ctx, "ws_b"); ws.DisabledAt != nil {
		t.Fatal("restoring kept it stopped")
	}
}

// Deleting a stopped workspace takes its tasks, runs and setup, leaves other
// workspaces alone, and moves an agent it shares to the other workspace.
func TestPurgingAWorkspaceKeepsTheOthers(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_b", Name: "B", Slug: "b"}); err != nil {
		t.Fatal(err)
	}
	goneTask, goneRun := fillWorkspace(t, s, "ws_b", "gone")
	keptTask, keptRun := fillWorkspace(t, s, DefaultWorkspaceID, "kept")
	if err := s.UpsertAgent(ctx, &domain.Agent{ID: "agent_shared", WorkspaceID: "ws_b", Name: "shared"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO agent_workspaces (agent_id, workspace_id, created_at_ms) VALUES ('agent_shared', 'ws_b', 1), ('agent_shared', ?, 1)`, DefaultWorkspaceID); err != nil {
		t.Fatal(err)
	}
	contents, err := s.CountWorkspaceContents(ctx, "ws_b")
	if err != nil || contents.Tasks != 1 || contents.Runs != 1 || contents.Agents != 2 {
		t.Fatalf("contents = %+v err=%v", contents, err)
	}
	if err := s.DisableWorkspace(ctx, "ws_b"); err != nil {
		t.Fatal(err)
	}
	if err := s.PurgeWorkspace(ctx, "ws_b"); err != nil {
		t.Fatal(err)
	}
	if ws, _ := s.GetWorkspace(ctx, "ws_b"); ws != nil {
		t.Fatal("the workspace is still there")
	}
	for _, q := range []struct {
		query string
		arg   string
		want  int
	}{
		{`SELECT COUNT(*) FROM tasks WHERE id = ?`, goneTask, 0},
		{`SELECT COUNT(*) FROM task_comments WHERE task_id = ?`, goneTask, 0},
		{`SELECT COUNT(*) FROM runs WHERE id = ?`, goneRun, 0},
		{`SELECT COUNT(*) FROM run_events WHERE run_id = ?`, goneRun, 0},
		{`SELECT COUNT(*) FROM agents WHERE id = ?`, "agent_gone", 0},
		{`SELECT COUNT(*) FROM tasks WHERE id = ?`, keptTask, 1},
		{`SELECT COUNT(*) FROM task_comments WHERE task_id = ?`, keptTask, 1},
		{`SELECT COUNT(*) FROM run_events WHERE run_id = ?`, keptRun, 1},
		{`SELECT COUNT(*) FROM agents WHERE id = ?`, "agent_kept", 1},
		{`SELECT COUNT(*) FROM agents WHERE id = 'agent_shared' AND workspace_id = ?`, DefaultWorkspaceID, 1},
	} {
		if got := count(t, s, q.query, q.arg); got != q.want {
			t.Errorf("%s [%s] = %d, want %d", q.query, q.arg, got, q.want)
		}
	}
}

// A stopped workspace neither syncs nor runs scheduled automations; both
// come back when it is restored.
func TestStoppedWorkspacePausesSyncAndSchedules(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_b", Name: "B", Slug: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertBinding(ctx, &domain.ResourceBinding{ID: "bind_b", WorkspaceID: "ws_b", ConnectionID: "conn", Provider: "github",
		ExternalID: "acme/b", Kind: "repo", Direction: "read_write", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	next := time.Now().Add(-time.Minute)
	if err := s.UpsertAutomation(ctx, &domain.Automation{ID: "auto_b", WorkspaceID: "ws_b", Name: "nightly", Schedule: "0 1 * * *",
		AgentID: "claude", Enabled: true, NextRun: &next}); err != nil {
		t.Fatal(err)
	}
	has := func() (binding, due bool) {
		bindings, _ := s.ListAllBindings(ctx)
		for _, b := range bindings {
			binding = binding || b.ID == "bind_b"
		}
		automations, _ := s.DueAutomations(ctx, time.Now())
		for _, a := range automations {
			due = due || a.ID == "auto_b"
		}
		return binding, due
	}
	if binding, due := has(); !binding || !due {
		t.Fatalf("open workspace: binding %v, due %v", binding, due)
	}
	if err := s.DisableWorkspace(ctx, "ws_b"); err != nil {
		t.Fatal(err)
	}
	if binding, due := has(); binding || due {
		t.Fatalf("stopped workspace: binding %v, due %v", binding, due)
	}
	if err := s.EnableWorkspace(ctx, "ws_b"); err != nil {
		t.Fatal(err)
	}
	if binding, due := has(); !binding || !due {
		t.Fatalf("restored workspace: binding %v, due %v", binding, due)
	}
}
