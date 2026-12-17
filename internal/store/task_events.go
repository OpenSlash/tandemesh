package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// AddTaskEvent appends a human or system action to a task timeline.
func (s *Store) AddTaskEvent(ctx context.Context, e *domain.TaskEvent) error {
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now().UTC()
	}
	payload, _ := json.Marshal(e.Payload)
	_, err := s.db.ExecContext(ctx, `INSERT INTO task_events (id, task_id, actor, type, payload, created_at_ms)
		VALUES (?,?,?,?,?,?)`, e.ID, e.TaskID, e.Actor, e.Type, string(payload), ms(e.CreatedAt))
	return err
}

// ListTaskEvents returns task events in creation order.
func (s *Store) ListTaskEvents(ctx context.Context, taskID string) ([]*domain.TaskEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, task_id, actor, type, payload, created_at_ms
		FROM task_events WHERE task_id = ? ORDER BY created_at_ms ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.TaskEvent
	for rows.Next() {
		var (
			e       domain.TaskEvent
			payload string
			created int64
		)
		if err := rows.Scan(&e.ID, &e.TaskID, &e.Actor, &e.Type, &payload, &created); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(payload), &e.Payload)
		e.CreatedAt = fromMS(created)
		out = append(out, &e)
	}
	return out, rows.Err()
}

// AssignedBy says who or what assigned a task: a person (Actor), or a rule,
// automation or the platform (Via, with its Name).
type AssignedBy struct {
	Actor string
	Via   string
	Name  string
}

// Ways a task gets assigned.
const (
	AssignedByHand       = "manual"
	AssignedByRule       = "rule"
	AssignedByAutomation = "automation"
	AssignedByPlatform   = "platform"
)

// assignTaskTx sets a task's agent or group and, when that changes it, adds
// a task.assignee event in the same transaction, so the activity shows
// every assignment and nothing that did not happen.
func assignTaskTx(ctx context.Context, tx *sql.Tx, taskID, agentID, groupID string, by AssignedBy) error {
	var oldAgent, oldGroup string
	err := tx.QueryRowContext(ctx, `SELECT assignee_agent_id, assignee_group_id FROM tasks WHERE id = ?`, taskID).Scan(&oldAgent, &oldGroup)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read assignee: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET assignee_agent_id = ?, assignee_group_id = ?,
	assignee_member_id = CASE WHEN origin = 'local' OR provider = 'local' THEN '' ELSE assignee_member_id END,
	assignee = CASE WHEN origin = 'local' OR provider = 'local' THEN '' ELSE assignee END,
	updated_at_ms = ? WHERE id = ?`, agentID, groupID, ms(time.Now()), taskID); err != nil {
		return fmt.Errorf("assign task: %w", err)
	}
	if oldAgent == agentID && oldGroup == groupID {
		return nil
	}
	return addTaskEventTx(ctx, tx, taskID, by.Actor, "task.assignee", assigneePayload(map[string]any{
		"agentId": agentID, "groupId": groupID,
	}, by))
}

func assigneePayload(p map[string]any, by AssignedBy) map[string]any {
	via := by.Via
	if via == "" {
		via = AssignedByHand
	}
	p["via"] = via
	if by.Name != "" {
		p["viaName"] = by.Name
	}
	return p
}

func addTaskEventTx(ctx context.Context, tx *sql.Tx, taskID, actor, typ string, payload map[string]any) error {
	raw, _ := json.Marshal(payload)
	_, err := tx.ExecContext(ctx, `INSERT INTO task_events (id, task_id, actor, type, payload, created_at_ms)
		VALUES (?,?,?,?,?,?)`, "te_"+ulid.Make().String(), taskID, actor, typ, string(raw), ms(time.Now()))
	if err != nil {
		return fmt.Errorf("record %s: %w", typ, err)
	}
	return nil
}

// addPlatformAssigneeTx records that the platform assigned a task to someone
// (empty: unassigned), and to which member that is, when one is mapped.
func addPlatformAssigneeTx(ctx context.Context, tx *sql.Tx, taskID, provider, login string) error {
	p := map[string]any{"provider": provider, "assignee": login}
	if login != "" {
		var member string
		err := tx.QueryRowContext(ctx, `SELECT member_id FROM member_identities WHERE provider = ? AND login = ? LIMIT 1`, provider, login).Scan(&member)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("find member: %w", err)
		}
		if member != "" {
			p["memberId"] = member
		}
	}
	return addTaskEventTx(ctx, tx, taskID, "", "task.assignee", assigneePayload(p, AssignedBy{Via: AssignedByPlatform}))
}
