package store

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// taskExecution is evaluated in a query over tasks and yields
// "state|reason|run|since_ms", or "" when nothing happens on the task. What
// blocks an agent comes first, then work under way, then how the last run
// ended, until the task is closed. A run that ended well is to review, unless
// it was part of a group that then stopped without finishing, or its agent
// said it skipped the task or handed it back to a person. A chat with a
// group's lead is talk about the work, not work, so its runs are left out.
const taskExecution = `COALESCE(
	(SELECT 'needs_you|approval|' || r.id || '|' || a.requested_at_ms FROM approvals a JOIN runs r ON r.id = a.run_id
		WHERE r.task_id = tasks.id AND a.status = 'pending' AND ` + notLeadChatR + ` ORDER BY a.requested_at_ms LIMIT 1),
	(SELECT 'needs_you|question|' || r.id || '|' || q.created_at_ms FROM agent_questions q JOIN runs r ON r.id = q.run_id
		WHERE r.task_id = tasks.id AND q.status = 'pending' AND ` + notLeadChatR + ` ORDER BY q.created_at_ms LIMIT 1),
	(SELECT 'needs_you|confirm||' || n.created_at_ms FROM notifications n
		WHERE n.link = '/tasks/' || tasks.id AND n.dedupe_key != '' AND n.read_at_ms = 0 AND n.type = 'plan.confirm'
		ORDER BY n.created_at_ms LIMIT 1),
	(SELECT 'needs_you|interrupted|' || runs.id || '|' || runs.created_at_ms FROM runs
		WHERE runs.task_id = tasks.id AND ` + runInterrupted + ` AND ` + notLeadChatRuns + ` ORDER BY runs.created_at_ms LIMIT 1),
	(SELECT 'running||' || r.id || '|' || COALESCE(r.started_at_ms, r.created_at_ms) FROM runs r
		WHERE r.task_id = tasks.id AND r.status IN ('leased','preparing','running','waiting_approval','finalizing') AND ` + notLeadChatR + `
		ORDER BY COALESCE(r.started_at_ms, r.created_at_ms) LIMIT 1),
	(SELECT 'queued||' || r.id || '|' || r.created_at_ms FROM runs r
		WHERE r.task_id = tasks.id AND r.status = 'queued' AND ` + notLeadChatR + ` ORDER BY r.created_at_ms LIMIT 1),
	(SELECT 'running|||' || g.created_at_ms FROM group_runs g
		WHERE g.task_id = tasks.id AND g.status = 'running' ORDER BY g.created_at_ms LIMIT 1),
	CASE WHEN tasks.status NOT IN ('done', 'cancelled') THEN COALESCE(
		(SELECT 'needs_you|' || CASE n.type WHEN 'group.unpublished' THEN 'unpublished' ELSE 'failed' END || '||' || n.created_at_ms FROM notifications n
			WHERE n.link = '/tasks/' || tasks.id AND n.read_at_ms = 0 AND n.type IN ('group.failed', 'group.unpublished', 'dispatch.failed')
			ORDER BY n.created_at_ms DESC LIMIT 1),
		(SELECT CASE WHEN l.status = 'failed' THEN
				CASE WHEN EXISTS (SELECT 1 FROM notifications n WHERE n.link = '/runs/' || l.id AND n.dedupe_key != ''
					AND n.read_at_ms = 0 AND n.type = 'run.failed') THEN 'needs_you|failed|' ELSE 'failed||' END
				|| l.id || '|' || COALESCE(l.ended_at_ms, l.created_at_ms)
			WHEN l.status = 'succeeded' AND l.outcome = 'skipped' THEN 'skipped||' || l.id || '|' || COALESCE(l.ended_at_ms, l.created_at_ms)
			WHEN l.status = 'succeeded' AND l.outcome = 'handed_back' THEN 'needs_you|handed_back|' || l.id || '|' || COALESCE(l.ended_at_ms, l.created_at_ms)
			WHEN l.status = 'succeeded' AND NOT EXISTS (SELECT 1 FROM group_runs g WHERE g.task_id = tasks.id
				AND g.status IN ('failed', 'cancelled') AND g.updated_at_ms >= l.created_at_ms)
				THEN 'to_review||' || l.id || '|' || COALESCE(l.ended_at_ms, l.created_at_ms) END
			FROM runs l WHERE l.task_id = tasks.id AND l.status IN ('succeeded','failed','cancelled') AND ` + notLeadChatL + `
			ORDER BY COALESCE(l.ended_at_ms, l.created_at_ms) DESC LIMIT 1)) END,
	'')`

// notLeadChatR and notLeadChatL keep out a run, aliased r or l, that answers
// a chat with a group's lead.
const (
	notLeadChatR = `r.session_id NOT IN (SELECT id FROM agent_sessions WHERE group_run_id != '')`
	notLeadChatL = `l.session_id NOT IN (SELECT id FROM agent_sessions WHERE group_run_id != '')`
	// notLeadChatRuns is the same for a run not aliased at all.
	notLeadChatRuns = `runs.session_id NOT IN (SELECT id FROM agent_sessions WHERE group_run_id != '')`
)

func parseExecution(raw string) *domain.TaskExecution {
	parts := strings.SplitN(raw, "|", 4)
	if len(parts) != 4 {
		return nil
	}
	since, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		return nil
	}
	return &domain.TaskExecution{State: parts[0], Reason: parts[1], RunID: parts[2], Since: fromMS(since)}
}

// locateExecutions adds the agent, session and machine of each task's run.
func (s *Store) locateExecutions(ctx context.Context, tasks []*domain.Task) error {
	byRun := map[string]*domain.TaskExecution{}
	var ids []string
	for _, t := range tasks {
		if t.Execution != nil && t.Execution.RunID != "" {
			byRun[t.Execution.RunID] = t.Execution
			ids = append(ids, t.Execution.RunID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var args []any
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, r.agent_id, r.session_id, r.machine_id, COALESCE(m.name, ''), r.outcome_reason
		FROM runs r LEFT JOIN machines m ON m.id = r.machine_id WHERE `+inClause("r.id", ids, &args), args...)
	if err != nil {
		return fmt.Errorf("locate executions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, agent, session, machine, name, note string
		if err := rows.Scan(&id, &agent, &session, &machine, &name, &note); err != nil {
			return err
		}
		e := byRun[id]
		e.AgentID, e.SessionID, e.MachineID, e.MachineName = agent, session, machine, name
		if e.State == domain.ExecutionSkipped || e.Reason == domain.AttentionHandedBack {
			e.Note = note
		}
	}
	return rows.Err()
}
