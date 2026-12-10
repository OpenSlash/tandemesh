package store

import (
	"context"
	"fmt"
)

// ErrTaskBusy means a task still has work under way and cannot be deleted.
var ErrTaskBusy = fmt.Errorf("task has active runs or a running group")

// taskOwned are the tables whose rows belong to a task and go with it.
var taskOwned = []string{
	"task_inbox", "task_comments", "task_notes", "group_runs", "task_events",
	"external_comments", "dispatches", "decision_gates", "diff_annotations",
	"task_pull_requests", "comment_threads", "task_commits", "task_attachments",
	"import_items", "task_fields", "comment_deliveries",
}

// taskReferenced are execution facts that outlive the task: they lose the
// link but stay in the history.
var taskReferenced = []string{"runs", "agent_messages", "worktrees", "agent_sessions", "workflow_runs"}

// DeleteLocalTask removes a task created in Tandemesh and what belongs to
// it. Runs and other execution records stay, unlinked. A task synced from a
// tracker is not deleted: the tracker would bring it back. It reports
// whether a task was deleted.
func (s *Store) DeleteLocalTask(ctx context.Context, id string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var busy int
	if err := tx.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM runs WHERE task_id = ? AND status IN ('queued','leased','preparing','running','waiting_approval','finalizing')) +
		(SELECT COUNT(*) FROM group_runs WHERE task_id = ? AND status = 'running')`, id, id).Scan(&busy); err != nil {
		return false, fmt.Errorf("check task work: %w", err)
	}
	if busy > 0 {
		return false, ErrTaskBusy
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE id = ? AND provider = 'local'`, id)
	if err != nil {
		return false, fmt.Errorf("delete task: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	for _, table := range taskOwned {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE task_id = ?`, id); err != nil {
			return false, fmt.Errorf("delete %s: %w", table, err)
		}
	}
	for _, table := range taskReferenced {
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET task_id = '' WHERE task_id = ?`, id); err != nil {
			return false, fmt.Errorf("unlink %s: %w", table, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM task_dependencies WHERE task_id = ? OR depends_on = ?`, id, id); err != nil {
		return false, fmt.Errorf("delete dependencies: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET parent_id = '' WHERE parent_id = ?`, id); err != nil {
		return false, fmt.Errorf("unlink subtasks: %w", err)
	}
	return true, tx.Commit()
}
