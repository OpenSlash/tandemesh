package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

const ruleColumns = `SELECT id, workspace_id, name, provider, instance, label, author, assignee,
	agent_id, group_id, repo, auto_dispatch, policy, enabled, priority, created_at_ms, skip_json FROM assignment_rules`

func scanRule(row interface{ Scan(...any) error }) (*domain.AssignmentRule, error) {
	var (
		r                     domain.AssignmentRule
		autoDispatch, enabled int
		created               int64
		skip                  string
	)
	if err := row.Scan(&r.ID, &r.WorkspaceID, &r.Name, &r.Provider, &r.Instance, &r.Label, &r.Author,
		&r.Assignee, &r.AgentID, &r.GroupID, &r.Repo, &autoDispatch, &r.Policy, &enabled, &r.Priority, &created, &skip); err != nil {
		return nil, err
	}
	r.AutoDispatch, r.Enabled, r.CreatedAt = autoDispatch == 1, enabled == 1, fromMS(created)
	r.Skip = parseSkip(skip)
	return &r, nil
}

// skipJSON stores an empty check as "" so rows without one stay as they were.
func skipJSON(s domain.Skip) string {
	if s = s.Clean(); s.Empty() {
		return ""
	}
	b, _ := json.Marshal(s) // a struct of string slices always marshals
	return string(b)
}

// parseSkip reads a stored check; a row without one, or one that does not
// parse, skips nothing.
func parseSkip(raw string) domain.Skip {
	var s domain.Skip
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &s)
	}
	return s
}

// GetAssignmentRule returns a rule, or nil when there is none.
func (s *Store) GetAssignmentRule(ctx context.Context, id string) (*domain.AssignmentRule, error) {
	r, err := scanRule(s.db.QueryRowContext(ctx, ruleColumns+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

// ListAssignmentRules returns workspace rules ordered by priority.
func (s *Store) ListAssignmentRules(ctx context.Context, workspaceID string) ([]*domain.AssignmentRule, error) {
	rows, err := s.db.QueryContext(ctx, ruleColumns+` WHERE workspace_id = ? ORDER BY priority DESC, created_at_ms ASC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.AssignmentRule
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// moveRoutingAutomations turns the automations that assigned synced tasks,
// as the automations page once made them, into assignment rules.
func (s *Store) moveRoutingAutomations(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM automations WHERE trigger_kind = 'task.synced'`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		a, err := s.GetAutomation(ctx, id)
		if err != nil || a == nil {
			return err
		}
		option := func(key string) string { v, _ := a.Writeback[key].(string); return v }
		auto, _ := a.Writeback["autoDispatch"].(bool)
		rule := &domain.AssignmentRule{
			ID: a.ID, WorkspaceID: a.WorkspaceID, Name: a.Name, Provider: a.Provider, Instance: a.Instance,
			Label: a.TriggerValue, Author: option("author"), Assignee: option("assignee"),
			AgentID: a.AgentID, GroupID: option("groupId"), Repo: a.Repo, AutoDispatch: auto, Policy: option("policy"),
			Enabled: a.Enabled, Priority: a.Priority, CreatedAt: a.CreatedAt,
		}
		if rule.GroupID != "" {
			rule.AgentID = ""
		}
		if rule.Policy == "" {
			rule.Policy = "conditional"
		}
		if err := s.UpsertAssignmentRule(ctx, rule); err != nil {
			return err
		}
		if _, err := s.DeleteAutomation(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// UpsertAssignmentRule stores a rule.
func (s *Store) UpsertAssignmentRule(ctx context.Context, r *domain.AssignmentRule) error {
	if r.WorkspaceID == "" {
		r.WorkspaceID = "ws_default"
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	auto, enabled := 0, 0
	if r.AutoDispatch {
		auto = 1
	}
	if r.Enabled {
		enabled = 1
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO assignment_rules
		(id, workspace_id, name, provider, instance, label, author, assignee, agent_id, group_id, repo,
		 auto_dispatch, policy, enabled, priority, created_at_ms, skip_json)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name, provider = excluded.provider, instance = excluded.instance,
			label = excluded.label, author = excluded.author, assignee = excluded.assignee,
			agent_id = excluded.agent_id, group_id = excluded.group_id, repo = excluded.repo, auto_dispatch = excluded.auto_dispatch,
			enabled = excluded.enabled, priority = excluded.priority, policy = excluded.policy, skip_json = excluded.skip_json`,
		r.ID, r.WorkspaceID, r.Name, r.Provider, r.Instance, r.Label, r.Author, r.Assignee,
		r.AgentID, r.GroupID, r.Repo, auto, r.Policy, enabled, r.Priority, ms(r.CreatedAt), skipJSON(r.Skip))
	return err
}

// DeleteAssignmentRule removes a rule.
func (s *Store) DeleteAssignmentRule(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM assignment_rules WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SetTaskAutoDispatched records that a rule already dispatched a task.
func (s *Store) SetTaskAutoDispatched(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET auto_dispatched_at_ms = ? WHERE id = ?`, ms(at), id)
	return err
}
