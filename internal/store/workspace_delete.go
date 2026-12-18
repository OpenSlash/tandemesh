package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrWorkspaceBusy means a workspace still has work under way.
	ErrWorkspaceBusy = errors.New("workspace has active runs or a running group")
	// ErrWorkspaceKept means the default or the last open workspace, which
	// is never stopped.
	ErrWorkspaceKept = errors.New("the default and the last open workspace cannot be stopped")
	// ErrWorkspaceActive means a workspace must be stopped before it is
	// deleted for good.
	ErrWorkspaceActive = errors.New("stop the workspace before deleting it")
)

// DefaultWorkspaceID is the workspace every install starts with.
const DefaultWorkspaceID = "ws_default"

func optionalMS(v int64) *time.Time {
	if v <= 0 {
		return nil
	}
	t := fromMS(v)
	return &t
}

// openWorkspace keeps rows of workspaces that are not stopped: a stopped
// workspace neither syncs nor runs automations.
const openWorkspace = `workspace_id NOT IN (SELECT id FROM workspaces WHERE disabled_at_ms > 0)`

const activeRunStates = `('queued','leased','preparing','running','waiting_approval','finalizing')`

type rowQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// workspaceBusy counts the work still under way in a workspace.
func workspaceBusy(ctx context.Context, q rowQueryer, id string) (bool, error) {
	var busy int
	if err := q.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM runs WHERE workspace_id = ? AND status IN `+activeRunStates+`) +
		(SELECT COUNT(*) FROM group_runs WHERE workspace_id = ? AND status = 'running')`, id, id).Scan(&busy); err != nil {
		return false, fmt.Errorf("check workspace work: %w", err)
	}
	return busy > 0, nil
}

// DisableWorkspace stops a workspace: it leaves lists and its syncing and
// automations pause, with everything kept for a restore.
func (s *Store) DisableWorkspace(ctx context.Context, id string) error {
	if id == DefaultWorkspaceID {
		return ErrWorkspaceKept
	}
	var open int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM workspaces WHERE disabled_at_ms = 0 AND id <> ?`, id).Scan(&open); err != nil {
		return fmt.Errorf("count workspaces: %w", err)
	}
	if open == 0 {
		return ErrWorkspaceKept
	}
	busy, err := workspaceBusy(ctx, s.db, id)
	if err != nil {
		return err
	}
	if busy {
		return ErrWorkspaceBusy
	}
	_, err = s.db.ExecContext(ctx, `UPDATE workspaces SET disabled_at_ms = ? WHERE id = ? AND disabled_at_ms = 0`, ms(time.Now()), id)
	return err
}

// EnableWorkspace restores a stopped workspace.
func (s *Store) EnableWorkspace(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE workspaces SET disabled_at_ms = 0 WHERE id = ?`, id)
	return err
}

// WorkspaceContents counts what deleting a workspace takes with it.
type WorkspaceContents struct {
	Tasks       int `json:"tasks"`
	Runs        int `json:"runs"`
	Agents      int `json:"agents"`
	Groups      int `json:"groups"`
	Automations int `json:"automations"`
	Projects    int `json:"projects"`
	Documents   int `json:"documents"`
	Skills      int `json:"skills"`
}

// CountWorkspaceContents counts a workspace's tasks, runs and setup.
func (s *Store) CountWorkspaceContents(ctx context.Context, id string) (WorkspaceContents, error) {
	var c WorkspaceContents
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM tasks WHERE workspace_id = ?),
		(SELECT COUNT(*) FROM runs WHERE workspace_id = ?),
		(SELECT COUNT(*) FROM agents WHERE workspace_id = ?),
		(SELECT COUNT(*) FROM groups WHERE workspace_id = ?),
		(SELECT COUNT(*) FROM automations WHERE workspace_id = ?),
		(SELECT COUNT(*) FROM resource_bindings WHERE workspace_id = ?),
		(SELECT COUNT(*) FROM documents WHERE workspace_id = ?),
		(SELECT COUNT(*) FROM skills WHERE workspace_id = ?)`,
		id, id, id, id, id, id, id, id).Scan(&c.Tasks, &c.Runs, &c.Agents, &c.Groups, &c.Automations, &c.Projects, &c.Documents, &c.Skills)
	if err != nil {
		return c, fmt.Errorf("count workspace contents: %w", err)
	}
	return c, nil
}

// Rows that belong to something in the workspace go first, by the column
// that links them; then the workspace's own rows. Shared things stay:
// personal accounts, credentials, connections and machines serve every
// workspace, and the audit log keeps the record of the deletion.
var workspacePurge = []struct{ table, where string }{
	// what belongs to the workspace's tasks
	{"task_inbox", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	{"task_comments", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	{"task_notes", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	{"task_events", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	{"external_comments", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	{"decision_gates", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	{"task_attachments", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	{"task_fields", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	{"import_items", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	{"task_dependencies", "task_id IN (SELECT id FROM tasks WHERE workspace_id = ?) OR depends_on IN (SELECT id FROM tasks WHERE workspace_id = ?)"},
	// what belongs to the workspace's runs
	{"run_events", "run_id IN (SELECT id FROM runs WHERE workspace_id = ?)"},
	{"approvals", "run_id IN (SELECT id FROM runs WHERE workspace_id = ?)"},
	{"agent_questions", "run_id IN (SELECT id FROM runs WHERE workspace_id = ?)"},
	{"idempotency", "run_id IN (SELECT id FROM runs WHERE workspace_id = ?)"},
	{"outbox", "run_id IN (SELECT id FROM runs WHERE workspace_id = ?)"},
	{"webhook_deliveries", "run_id IN (SELECT id FROM runs WHERE workspace_id = ?) OR automation_id IN (SELECT id FROM automations WHERE workspace_id = ?)"},
	{"worktree_cleanups", "run_id IN (SELECT id FROM runs WHERE workspace_id = ?)"},
	// what belongs to the workspace's sessions, conversations, groups and skills
	{"session_messages", "session_id IN (SELECT id FROM agent_sessions WHERE workspace_id = ?) OR run_id IN (SELECT id FROM runs WHERE workspace_id = ?)"},
	{"session_comments", "session_id IN (SELECT id FROM agent_sessions WHERE workspace_id = ?)"},
	{"session_shares", "session_id IN (SELECT id FROM agent_sessions WHERE workspace_id = ?)"},
	{"git_jobs", "session_id IN (SELECT id FROM agent_sessions WHERE workspace_id = ?)"},
	{"conversation_messages", "conversation_id IN (SELECT id FROM agent_conversations WHERE workspace_id = ?)"},
	{"group_members", "group_id IN (SELECT id FROM groups WHERE workspace_id = ?)"},
	{"group_memories", "group_id IN (SELECT id FROM groups WHERE workspace_id = ?)"},
	{"skill_files", "skill_id IN (SELECT id FROM skills WHERE workspace_id = ?)"},
	{"binding_sync_cursors", "binding_id IN (SELECT id FROM resource_bindings WHERE workspace_id = ?)"},
	{"import_items", "batch_id IN (SELECT id FROM import_batches WHERE workspace_id = ?)"},
	// the workspace's own rows
	{"agent_messages", "workspace_id = ?"},
	{"agent_sessions", "workspace_id = ?"},
	{"agent_conversations", "workspace_id = ?"},
	{"assignment_rules", "workspace_id = ?"},
	{"automations", "workspace_id = ?"},
	{"comment_deliveries", "workspace_id = ?"},
	{"comment_threads", "workspace_id = ?"},
	{"diff_annotations", "workspace_id = ?"},
	{"dispatches", "workspace_id = ?"},
	{"documents", "workspace_id = ?"},
	{"external_identities", "workspace_id = ?"},
	{"group_runs", "workspace_id = ?"},
	{"groups", "workspace_id = ?"},
	{"import_batches", "workspace_id = ?"},
	{"iterations", "workspace_id = ?"},
	{"mobile_pairings", "workspace_id = ?"},
	{"notifications", "workspace_id = ?"},
	{"resource_bindings", "workspace_id = ?"},
	{"saved_views", "workspace_id = ?"},
	{"skills", "workspace_id = ?"},
	{"task_commits", "workspace_id = ?"},
	{"task_pull_requests", "workspace_id = ?"},
	{"terminal_sessions", "workspace_id = ?"},
	{"worktrees", "workspace_id = ?"},
	{"runs", "workspace_id = ?"},
	{"tasks", "workspace_id = ?"},
}

// PurgeWorkspace deletes a stopped workspace and everything in it, in one
// transaction. Agents it shares with another workspace move there instead.
// Work on the platforms is untouched: what is deleted are local copies and
// execution history.
func (s *Store) PurgeWorkspace(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var disabled int64
	if err := tx.QueryRowContext(ctx, `SELECT disabled_at_ms FROM workspaces WHERE id = ?`, id).Scan(&disabled); err != nil {
		return fmt.Errorf("read workspace: %w", err)
	}
	if disabled == 0 {
		return ErrWorkspaceActive
	}
	busy, err := workspaceBusy(ctx, tx, id)
	if err != nil {
		return err
	}
	if busy {
		return ErrWorkspaceBusy
	}
	// An agent also used by another workspace moves there.
	if _, err := tx.ExecContext(ctx, `UPDATE agents SET workspace_id = (
			SELECT MIN(aw.workspace_id) FROM agent_workspaces aw WHERE aw.agent_id = agents.id AND aw.workspace_id <> ?)
		WHERE workspace_id = ? AND EXISTS (
			SELECT 1 FROM agent_workspaces aw WHERE aw.agent_id = agents.id AND aw.workspace_id <> ?)`, id, id, id); err != nil {
		return fmt.Errorf("move shared agents: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_workspaces WHERE workspace_id = ?`, id); err != nil {
		return fmt.Errorf("delete agent_workspaces: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM agents WHERE workspace_id = ?`, id); err != nil {
		return fmt.Errorf("delete agents: %w", err)
	}
	for _, p := range workspacePurge {
		args := make([]any, 0, 2)
		for range countPlaceholders(p.where) {
			args = append(args, id)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+p.table+` WHERE `+p.where, args...); err != nil {
			return fmt.Errorf("delete %s: %w", p.table, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE connections SET automation_id = '' WHERE automation_id NOT IN (SELECT id FROM automations)`); err != nil {
		return fmt.Errorf("unlink connections: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM workspaces WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete workspace: %w", err)
	}
	return tx.Commit()
}

func countPlaceholders(where string) int {
	n := 0
	for _, r := range where {
		if r == '?' {
			n++
		}
	}
	return n
}
