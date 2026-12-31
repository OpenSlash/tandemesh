package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// CreateAgentSession inserts a persistent agent conversation.
func (s *Store) CreateAgentSession(ctx context.Context, sess *domain.AgentSession) (*domain.AgentSession, error) {
	if sess.ID == "" {
		sess.ID = "ses_" + ulid.Make().String()
	}
	if sess.Mode == "" {
		sess.Mode = "chat"
	}
	if sess.Status == "" {
		sess.Status = "active"
	}
	now := time.Now().UTC()
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = now
	}
	sess.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, `INSERT INTO agent_sessions
		(id, workspace_id, task_id, agent_id, backend, model, reasoning, mode, title, repo, base, worktree_id, status, backend_session_id, last_run_id, created_by, created_at_ms, updated_at_ms, seed_context, group_run_id, group_id)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sess.ID, sess.WorkspaceID, sess.TaskID, sess.AgentID, sess.Backend, sess.Model, sess.Reasoning, sess.Mode, sess.Title,
		sess.Repo, sess.Base, sess.WorktreeID, sess.Status, sess.BackendSessionID, sess.LastRunID, sess.CreatedBy, ms(sess.CreatedAt), ms(sess.UpdatedAt), sess.Context, sess.GroupRunID, sess.GroupID)
	if err != nil {
		return nil, err
	}
	return sess, nil
}

// GetAgentSession returns a session or nil.
func (s *Store) GetAgentSession(ctx context.Context, id string) (*domain.AgentSession, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, task_id, agent_id, backend, model, reasoning, mode, title, repo, base, worktree_id, status,
		(SELECT status FROM runs r WHERE r.session_id = agent_sessions.id ORDER BY r.created_at_ms DESC LIMIT 1),
		backend_session_id, last_run_id, created_by, created_at_ms, updated_at_ms, seed_context, closed_at_ms, group_run_id, group_id, `+sessionAttention+` FROM agent_sessions WHERE id = ?`, id)
	return scanAgentSession(row)
}

// ListAgentSessions returns sessions filtered by workspace, task or status.
func (s *Store) ListAgentSessions(ctx context.Context, f SessionFilter, p Page) ([]*domain.AgentSession, string, error) {
	where := []string{"1 = 1"}
	var args []any
	if f.Workspaces != nil {
		where = append(where, inClause("workspace_id", f.Workspaces, &args))
	}
	if f.Task != "" {
		where = append(where, "task_id = ?")
		args = append(args, f.Task)
	}
	if f.Agent != "" {
		where = append(where, "agent_id = ?")
		args = append(args, f.Agent)
	}
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	} else {
		where = append(where, "status != 'archived'")
	}
	if f.Active {
		where = append(where, `(SELECT r.status FROM runs r WHERE r.session_id = agent_sessions.id ORDER BY r.created_at_ms DESC LIMIT 1) IN (?,?,?,?,?,?)`)
		args = append(args, string(domain.RunQueued), string(domain.RunLeased), string(domain.RunPreparing),
			string(domain.RunRunning), string(domain.RunWaitingApproval), string(domain.RunFinalizing))
	}
	if f.Attention {
		where = append(where, sessionAttention+" != ''")
	}
	if f.Role != "" {
		where = append(where, "agent_id IN (SELECT id FROM agents WHERE role = ?)")
		args = append(args, f.Role)
	}
	if f.ExcludeRole != "" {
		where = append(where, "agent_id NOT IN (SELECT id FROM agents WHERE role = ?)")
		args = append(args, f.ExcludeRole)
	}
	order, limit, err := p.keyset("updated_at_ms", "id", 100, 200, &where, &args)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, task_id, agent_id, backend, model, reasoning, mode, title, repo, base, worktree_id, status,
		(SELECT status FROM runs r WHERE r.session_id = agent_sessions.id ORDER BY r.created_at_ms DESC LIMIT 1),
		backend_session_id, last_run_id, created_by, created_at_ms, updated_at_ms, seed_context, closed_at_ms, group_run_id, group_id, `+sessionAttention+` FROM agent_sessions WHERE `+
		strings.Join(where, " AND ")+order, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list agent sessions: %w", err)
	}
	defer rows.Close()
	var out []*domain.AgentSession
	for rows.Next() {
		sess, err := scanAgentSession(rows)
		if err != nil {
			return nil, "", err
		}
		out = append(out, sess)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	out, next := paged(out, limit, func(a *domain.AgentSession) (int64, string) { return ms(a.UpdatedAt), a.ID })
	return out, next, nil
}

// SessionFilter narrows a session listing. Workspaces, when not nil, keeps
// sessions in these workspaces only.
type SessionFilter struct {
	Workspaces []string
	Task       string
	Agent      string
	Status     string
	// Active keeps sessions whose latest run is still queued or under way,
	// including runs waiting on an approval.
	Active bool
	// Attention keeps sessions waiting on a person.
	Attention bool
	// Role keeps sessions of agents with this role, and ExcludeRole drops
	// them: the assistant's chats are listed apart from other agents'.
	Role        string
	ExcludeRole string
}

// FindReusableAgentSession returns the latest active session for a task and
// agent. An empty taskID selects an agent-level persistent session.
func (s *Store) FindReusableAgentSession(ctx context.Context, workspaceID, taskID, agentID string) (*domain.AgentSession, error) {
	return s.findReusableAgentSession(ctx, workspaceID, taskID, agentID, "", true)
}

// FindGroupChat returns the open chat with a group's lead about one group
// run, or nil.
func (s *Store) FindGroupChat(ctx context.Context, groupRunID string) (*domain.AgentSession, error) {
	return scanAgentSession(s.db.QueryRowContext(ctx, `SELECT id, workspace_id, task_id, agent_id, backend, model, reasoning, mode, title, repo, base, worktree_id, status,
		(SELECT status FROM runs r WHERE r.session_id = agent_sessions.id ORDER BY r.created_at_ms DESC LIMIT 1),
		backend_session_id, last_run_id, created_by, created_at_ms, updated_at_ms, seed_context, closed_at_ms, group_run_id, group_id, `+sessionAttention+`
		FROM agent_sessions WHERE group_run_id = ? AND status = 'active' ORDER BY created_at_ms DESC LIMIT 1`, groupRunID))
}

// LastSessionRunAt is when the session's latest message was sent, or zero.
func (s *Store) LastSessionRunAt(ctx context.Context, sessionID string) (time.Time, error) {
	var at sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT MAX(created_at_ms) FROM runs WHERE session_id = ? AND NOT (status = 'cancelled' AND started_at_ms IS NULL)`, sessionID).Scan(&at); err != nil {
		return time.Time{}, err
	}
	if !at.Valid {
		return time.Time{}, nil
	}
	return fromMS(at.Int64), nil
}

// FindReusableAgentSessionForRepo scopes agent-level session reuse to one
// repository so a shared session never reuses another repository's checkout.
func (s *Store) FindReusableAgentSessionForRepo(ctx context.Context, workspaceID, taskID, agentID, repo string) (*domain.AgentSession, error) {
	return s.findReusableAgentSession(ctx, workspaceID, taskID, agentID, repo, false)
}

func (s *Store) findReusableAgentSession(ctx context.Context, workspaceID, taskID, agentID, repo string, wildcardRepo bool) (*domain.AgentSession, error) {
	q := `SELECT id, workspace_id, task_id, agent_id, backend, model, reasoning, mode, title, repo, base, worktree_id, status,
(SELECT status FROM runs r WHERE r.session_id = agent_sessions.id ORDER BY r.created_at_ms DESC LIMIT 1),
backend_session_id, last_run_id, created_by, created_at_ms, updated_at_ms, seed_context, closed_at_ms, group_run_id, group_id, ` + sessionAttention + `
FROM agent_sessions WHERE workspace_id = ? AND agent_id = ? AND status = 'active' AND created_by NOT LIKE 'guest:%' AND group_run_id = '' AND group_id = ''`
	args := []any{workspaceID, agentID}
	if taskID == "" {
		q += " AND task_id = ''"
		if !wildcardRepo {
			q += " AND repo = ?"
			args = append(args, repo)
		}
	} else {
		q += " AND task_id = ?"
		args = append(args, taskID)
	}
	q += " ORDER BY updated_at_ms DESC LIMIT 1"
	return scanAgentSession(s.db.QueryRowContext(ctx, q, args...))
}

// FindAgentSessionBy returns the latest open session an actor started with an
// agent on a task, or nil.
func (s *Store) FindAgentSessionBy(ctx context.Context, actor, taskID, agentID string) (*domain.AgentSession, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM agent_sessions WHERE created_by = ? AND task_id = ? AND agent_id = ? AND status = 'active'
		ORDER BY updated_at_ms DESC LIMIT 1`, actor, taskID, agentID).Scan(&id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find session: %w", err)
	}
	return s.GetAgentSession(ctx, id)
}

// SetAgentSessionWorktree binds a session to its persistent worktree.
func (s *Store) SetAgentSessionWorktree(ctx context.Context, id, worktreeID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET worktree_id = ?, updated_at_ms = ? WHERE id = ?`,
		worktreeID, ms(time.Now()), id)
	return err
}

// ClearAgentSessionContext removes the one-shot transcript seed.
func (s *Store) ClearAgentSessionContext(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET seed_context = '', updated_at_ms = ? WHERE id = ?`,
		ms(time.Now()), id)
	return err
}

// RecordSessionRun links a run to its session and stores the backend session id.
func (s *Store) RecordSessionRun(ctx context.Context, id, backendSessionID, runID string) error {
	if backendSessionID == "" {
		_, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET last_run_id = ?, status = 'active', updated_at_ms = ? WHERE id = ?`,
			runID, ms(time.Now()), id)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET backend_session_id = ?, last_run_id = ?, status = 'active', updated_at_ms = ? WHERE id = ?`,
		backendSessionID, runID, ms(time.Now()), id)
	return err
}

// SetAgentSessionStatus updates lifecycle state.
func (s *Store) SetAgentSessionStatus(ctx context.Context, id, status string) (*domain.AgentSession, error) {
	now := time.Now().UTC()
	q := `UPDATE agent_sessions SET status = ?, updated_at_ms = ? WHERE id = ?`
	args := []any{status, ms(now), id}
	if status == "closed" {
		q = `UPDATE agent_sessions SET status = ?, closed_at_ms = ?, updated_at_ms = ? WHERE id = ?`
		args = []any{status, ms(now), ms(now), id}
	}
	if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
		return nil, err
	}
	return s.GetAgentSession(ctx, id)
}

// ListRunsBySession returns runs attached to a session, oldest first.
func (s *Store) ListRunsBySession(ctx context.Context, sessionID string, limit int) ([]*domain.Run, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM runs WHERE session_id = ? ORDER BY created_at_ms ASC LIMIT ?`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CountSessionRuns returns the number of runs in a session.
func (s *Store) CountSessionRuns(ctx context.Context, sessionID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs WHERE session_id = ?`, sessionID).Scan(&n)
	return n, err
}

func scanAgentSession(sc interface{ Scan(...any) error }) (*domain.AgentSession, error) {
	var (
		sess    domain.AgentSession
		last    sql.NullString
		created int64
		updated int64
		closed  sql.NullInt64
		// attention is "reason|ref|since_ms", or "" when nothing waits.
		attention string
	)
	err := sc.Scan(&sess.ID, &sess.WorkspaceID, &sess.TaskID, &sess.AgentID, &sess.Backend, &sess.Model, &sess.Reasoning, &sess.Mode, &sess.Title,
		&sess.Repo, &sess.Base, &sess.WorktreeID, &sess.Status, &last, &sess.BackendSessionID, &sess.LastRunID, &sess.CreatedBy, &created, &updated, &sess.Context, &closed, &sess.GroupRunID, &sess.GroupID, &attention)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if last.Valid {
		sess.LastRunStatus = last.String
	}
	sess.Attention = parseAttention(attention)
	sess.CreatedAt = fromMS(created)
	sess.UpdatedAt = fromMS(updated)
	if closed.Valid {
		t := fromMS(closed.Int64)
		sess.ClosedAt = &t
	}
	return &sess, nil
}

// RenameAgentSession updates a session title.
func (s *Store) RenameAgentSession(ctx context.Context, id, title string) (*domain.AgentSession, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET title = ?, updated_at_ms = ? WHERE id = ?`,
		title, ms(time.Now()), id); err != nil {
		return nil, err
	}
	return s.GetAgentSession(ctx, id)
}

// SetAgentSessionModel changes the model of a session's next runs.
func (s *Store) SetAgentSessionModel(ctx context.Context, id, model string) (*domain.AgentSession, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET model = ? WHERE id = ?`, model, id); err != nil {
		return nil, err
	}
	return s.GetAgentSession(ctx, id)
}

// ArchiveUnusedAgentSession hides a session created for a run that was never
// admitted. Archiving instead of deleting keeps a session another caller may
// have already selected; sessions with runs are left untouched.
func (s *Store) ArchiveUnusedAgentSession(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET status = 'archived', updated_at_ms = ?
		WHERE id = ? AND NOT EXISTS (SELECT 1 FROM runs WHERE session_id = ?)`,
		ms(time.Now()), id, id)
	return err
}

// ArchiveAgentSession hides a session without deleting its history.
func (s *Store) ArchiveAgentSession(ctx context.Context, id string) (*domain.AgentSession, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET status = 'archived', updated_at_ms = ? WHERE id = ?`,
		ms(time.Now()), id); err != nil {
		return nil, err
	}
	return s.GetAgentSession(ctx, id)
}

// HandAgentSessionToGroupRun ties a group chat to the task and group run it
// handed its work to, once: a chat that already handed off is left as it is.
// note leads the chat's next message.
func (s *Store) HandAgentSessionToGroupRun(ctx context.Context, id, taskID, groupRunID, note string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET task_id = ?, group_run_id = ?, seed_context = ?, updated_at_ms = ?
		WHERE id = ? AND group_id != '' AND group_run_id = ''`, taskID, groupRunID, note, ms(time.Now().UTC()), id)
	if err != nil {
		return false, fmt.Errorf("hand session to group run: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
