package store

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// Attention is derived on read. Each expression yields "reason|ref|since_ms"
// for the oldest thing a run or session waits on, or "" when nothing does.
// Approvals come first: they block a running agent.

// runAttention is evaluated in a query over runs.
const runAttention = `COALESCE(
	(SELECT 'approval|' || a.id || '|' || a.requested_at_ms FROM approvals a
		WHERE a.run_id = runs.id AND a.status = 'pending' ORDER BY a.requested_at_ms LIMIT 1),
	(SELECT 'question|' || q.id || '|' || q.created_at_ms FROM agent_questions q
		WHERE q.run_id = runs.id AND q.status = 'pending' ORDER BY q.created_at_ms LIMIT 1),
	(SELECT 'failed|' || n.id || '|' || n.created_at_ms FROM notifications n
		WHERE n.link = '/runs/' || runs.id AND n.dedupe_key != '' AND n.read_at_ms = 0 AND n.type = 'run.failed' LIMIT 1),
	CASE WHEN ` + runInterrupted + ` THEN 'interrupted|' || runs.id || '|' ||
		(SELECT COALESCE(MAX(e.ts_ms), runs.created_at_ms) FROM run_events e WHERE e.run_id = runs.id) END,
	'')`

// runInterrupted holds for a run that lost its machine and waits in the
// queue with no session to continue; the next attempt starting clears it.
const runInterrupted = `(runs.status = 'queued' AND runs.attempt > 0 AND runs.affinity_machine_id = '')`

// sessionAttention is evaluated in a query over agent_sessions.
const sessionAttention = `COALESCE(
	(SELECT 'approval|' || a.id || '|' || a.requested_at_ms FROM approvals a JOIN runs r ON r.id = a.run_id
		WHERE r.session_id = agent_sessions.id AND a.status = 'pending' ORDER BY a.requested_at_ms LIMIT 1),
	(SELECT 'question|' || q.id || '|' || q.created_at_ms FROM agent_questions q
		WHERE q.session_id = agent_sessions.id AND q.status = 'pending' ORDER BY q.created_at_ms LIMIT 1),
	(SELECT 'failed|' || n.id || '|' || n.created_at_ms FROM notifications n
		WHERE agent_sessions.last_run_id != '' AND n.link = '/runs/' || agent_sessions.last_run_id
			AND n.dedupe_key != '' AND n.read_at_ms = 0 AND n.type = 'run.failed' LIMIT 1),
	'')`

func parseAttention(raw string) *domain.Attention {
	parts := strings.SplitN(raw, "|", 3)
	if len(parts) != 3 {
		return nil
	}
	since, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return nil
	}
	return &domain.Attention{Reason: parts[0], Ref: parts[1], Since: fromMS(since)}
}

// ListAttention returns every open attention item in the workspaces,
// oldest first, with finished work to review after what holds an agent up or
// went wrong. An approval is titled by the command it would run, which is
// what a person decides on, else by its tool. An item's owner is the run's creator, else its
// automation's, else the session's; empty means anyone in the workspace.
func (s *Store) ListAttention(ctx context.Context, workspaces []string) ([]*domain.AttentionItem, error) {
	var args []any
	q := `SELECT 'approval', a.id, a.requested_at_ms, r.workspace_id, r.id, r.session_id, r.automation_id, COALESCE(NULLIF(a.command, ''), a.tool),
			COALESCE(NULLIF(r.created_by, ''), au.created_by, ''), '', '', ''
		FROM approvals a JOIN runs r ON r.id = a.run_id LEFT JOIN automations au ON au.id = r.automation_id
		WHERE a.status = 'pending' AND ` + inClause("r.workspace_id", workspaces, &args) + `
	UNION ALL
	SELECT 'question', q.id, q.created_at_ms, s.workspace_id, q.run_id, q.session_id, COALESCE(r.automation_id, ''), q.question,
			COALESCE(NULLIF(r.created_by, ''), NULLIF(au.created_by, ''), s.created_by, ''), '', '', ''
		FROM agent_questions q JOIN agent_sessions s ON s.id = q.session_id
			LEFT JOIN runs r ON r.id = q.run_id LEFT JOIN automations au ON au.id = r.automation_id
		WHERE q.status = 'pending' AND ` + inClause("s.workspace_id", workspaces, &args) + `
	UNION ALL
	SELECT 'failed', n.id, n.created_at_ms, n.workspace_id, COALESCE(r.id, ''), COALESCE(r.session_id, ''), COALESCE(r.automation_id, ''), n.title,
			CASE WHEN r.created_by LIKE 'guest:%' THEN r.created_by ELSE n.user_id END, '', '', ''
		FROM notifications n LEFT JOIN runs r ON n.link = '/runs/' || r.id
		WHERE n.type = 'run.failed' AND n.dedupe_key != '' AND n.read_at_ms = 0 AND ` + inClause("n.workspace_id", workspaces, &args) + `
	UNION ALL
	SELECT 'interrupted', runs.id, (SELECT COALESCE(MAX(e.ts_ms), runs.created_at_ms) FROM run_events e WHERE e.run_id = runs.id),
			runs.workspace_id, runs.id, runs.session_id, runs.automation_id,
			COALESCE(NULLIF(runs.prompt, ''), runs.work_id), COALESCE(NULLIF(runs.created_by, ''), au.created_by, ''), '', '', ''
		FROM runs LEFT JOIN automations au ON au.id = runs.automation_id
		WHERE ` + runInterrupted + ` AND ` + inClause("runs.workspace_id", workspaces, &args) + `
	UNION ALL
	SELECT 'terminal', ts.terminal_id || '/' || ts.record_id, ts.updated_at_ms, t.workspace_id, '', t.agent_session_id, '',
			COALESCE(NULLIF(ts.msg, ''), NULLIF(ts.title, ''), NULLIF(ts.app, ''), t.shell), '', ts.terminal_id, ts.kind, ''
		FROM terminal_status ts JOIN terminal_sessions t ON t.id = ts.terminal_id
		WHERE ts.state = 'blocked' AND t.status = 'running' AND ` + inClause("t.workspace_id", workspaces, &args) + `
	UNION ALL
	SELECT CASE n.type WHEN 'plan.confirm' THEN 'confirm' ELSE 'failed' END, n.id, n.created_at_ms, n.workspace_id,
			'', '', '', n.title, n.user_id, '', '', SUBSTR(n.link, 8)
		FROM notifications n
		WHERE n.type IN ('plan.confirm', 'group.failed', 'group.unpublished', 'dispatch.failed') AND n.link LIKE '/tasks/%' AND n.read_at_ms = 0
			AND (n.type = 'plan.confirm' OR NOT EXISTS (SELECT 1 FROM tasks t WHERE t.id = SUBSTR(n.link, 8) AND t.status IN ('done', 'cancelled')))
			AND ` + inClause("n.workspace_id", workspaces, &args) + `
	ORDER BY 3 ASC, 2 ASC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list attention: %w", err)
	}
	defer rows.Close()
	var out []*domain.AttentionItem
	for rows.Next() {
		var (
			item  domain.AttentionItem
			since int64
		)
		if err := rows.Scan(&item.Reason, &item.Ref, &since, &item.WorkspaceID, &item.RunID, &item.SessionID,
			&item.AutomationID, &item.Title, &item.Owner, &item.TerminalID, &item.Kind, &item.TaskID); err != nil {
			return nil, err
		}
		item.Since = fromMS(since)
		out = append(out, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, item := range out {
		if item.Reason == domain.AttentionFailed && item.AutomationID != "" {
			if item.Count, err = s.FailStreak(ctx, item.AutomationID); err != nil {
				return nil, err
			}
		}
	}
	reviews, err := s.listReviews(ctx, workspaces)
	if err != nil {
		return nil, err
	}
	return append(out, reviews...), nil
}

// listReviews returns the open tasks whose last run ended well and that
// nobody has closed yet, oldest first: to review, or handed back by the
// agent. The item's ref is that run, so the next result on the same task is
// a new item.
func (s *Store) listReviews(ctx context.Context, workspaces []string) ([]*domain.AttentionItem, error) {
	var args []any
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.workspace_id, e.title, e.execution, r.session_id, r.automation_id,
			COALESCE(NULLIF(r.created_by, ''), au.created_by, ''), r.outcome_reason
		FROM (SELECT tasks.id, tasks.workspace_id, tasks.title, `+taskExecution+` AS execution FROM tasks
			WHERE tasks.status NOT IN ('done', 'cancelled') AND `+inClause("tasks.workspace_id", workspaces, &args)+`
				AND EXISTS (SELECT 1 FROM runs d WHERE d.task_id = tasks.id AND d.status = 'succeeded')) e
		JOIN runs r ON r.task_id = e.id AND (e.execution LIKE 'to_review||' || r.id || '|%'
			OR e.execution LIKE 'needs_you|handed_back|' || r.id || '|%')
		LEFT JOIN automations au ON au.id = r.automation_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list reviews: %w", err)
	}
	defer rows.Close()
	var out []*domain.AttentionItem
	for rows.Next() {
		var item domain.AttentionItem
		var raw string
		var note string
		if err := rows.Scan(&item.TaskID, &item.WorkspaceID, &item.Title, &raw, &item.SessionID, &item.AutomationID, &item.Owner, &note); err != nil {
			return nil, err
		}
		execution := parseExecution(raw)
		if execution == nil {
			continue
		}
		item.Reason, item.Ref, item.RunID, item.Since = domain.AttentionReview, execution.RunID, execution.RunID, execution.Since
		if execution.Reason == domain.AttentionHandedBack {
			item.Reason, item.Note = domain.AttentionHandedBack, note
		}
		out = append(out, &item)
	}
	slices.SortStableFunc(out, func(a, b *domain.AttentionItem) int { return a.Since.Compare(b.Since) })
	return out, rows.Err()
}

// Recovered reports whether the automation's run before this one failed.
func (s *Store) Recovered(ctx context.Context, run *domain.Run) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs WHERE automation_id = ? AND status = ?
		AND created_at_ms = (SELECT MAX(created_at_ms) FROM runs WHERE automation_id = ? AND id <> ? AND status IN (?, ?))`,
		run.AutomationID, string(domain.RunFailed), run.AutomationID, run.ID, string(domain.RunSucceeded), string(domain.RunFailed)).Scan(&n)
	return n > 0, err
}

// FailStreak counts an automation's failed runs since its last success.
func (s *Store) FailStreak(ctx context.Context, automationID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs WHERE automation_id = ? AND status = ?
		AND created_at_ms > COALESCE((SELECT MAX(created_at_ms) FROM runs WHERE automation_id = ? AND status = ?), 0)`,
		automationID, string(domain.RunFailed), automationID, string(domain.RunSucceeded)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count automation failures: %w", err)
	}
	return n, nil
}
