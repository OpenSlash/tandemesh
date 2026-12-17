package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// UpdateGroup renames a group and replaces its instructions.
func (s *Store) UpdateGroup(ctx context.Context, id, name, description string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE groups SET name = ?, description = ? WHERE id = ?`, name, description, id)
	return err
}

// SetGroupFlow saves the group's own flow; nil goes back to the default.
func (s *Store) SetGroupFlow(ctx context.Context, id string, flow *domain.GroupFlow) error {
	raw := ""
	if flow != nil {
		data, err := json.Marshal(flow)
		if err != nil {
			return err
		}
		raw = string(data)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE groups SET flow_json = ?, own_flow_json = '' WHERE id = ?`, raw, id)
	return err
}

// SetGroupOwnFlow saves the group's own flow in the steps every flow uses.
func (s *Store) SetGroupOwnFlow(ctx context.Context, id string, flow domain.Flow) error {
	raw, err := json.Marshal(domain.Flow{Steps: flow.Steps})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE groups SET own_flow_json = ?, flow_json = '' WHERE id = ?`, string(raw), id)
	return err
}

// ownFlowOf reads a stored own flow; an unreadable one counts as none.
func ownFlowOf(raw string) *domain.Flow {
	var flow domain.Flow
	if raw == "" || json.Unmarshal([]byte(raw), &flow) != nil || len(flow.Steps) == 0 {
		return nil
	}
	return &flow
}

// groupFlowOf reads a stored flow. One that no longer parses is dropped, so
// the group falls back to the default rather than stopping.
func groupFlowOf(raw string) *domain.GroupFlow {
	if raw == "" {
		return nil
	}
	var flow domain.GroupFlow
	if err := json.Unmarshal([]byte(raw), &flow); err != nil || len(flow.Steps) == 0 {
		return nil
	}
	return &flow
}

// DeleteGroup removes a group with its members and memories. Tasks assigned
// to it become unassigned.
func (s *Store) DeleteGroup(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	for _, q := range []string{
		`DELETE FROM group_members WHERE group_id = ?`,
		`DELETE FROM group_memories WHERE group_id = ?`,
		`UPDATE tasks SET assignee_group_id = '' WHERE assignee_group_id = ?`,
		`DELETE FROM groups WHERE id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return fmt.Errorf("delete group: %w", err)
		}
	}
	return tx.Commit()
}

// SetGroupMember adds or updates a member. Making a member the lead demotes
// the previous lead: a group has one.
func (s *Store) SetGroupMember(ctx context.Context, m *domain.GroupMember) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if m.Role == domain.RoleLead {
		if _, err := tx.ExecContext(ctx, `UPDATE group_members SET role = ? WHERE group_id = ? AND role = ? AND agent_id <> ?`,
			domain.RoleImplementer, m.GroupID, domain.RoleLead, m.AgentID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO group_members (group_id, agent_id, role, duty) VALUES (?,?,?,?)
		ON CONFLICT(group_id, agent_id) DO UPDATE SET role = excluded.role, duty = excluded.duty`, m.GroupID, m.AgentID, m.Role, m.Duty); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveGroupMember takes an agent out of a group.
func (s *Store) RemoveGroupMember(ctx context.Context, groupID, agentID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM group_members WHERE group_id = ? AND agent_id = ?`, groupID, agentID)
	return err
}

// AddGroupMemory stores one lesson.
func (s *Store) AddGroupMemory(ctx context.Context, m *domain.GroupMemory) error {
	if m.ID == "" {
		m.ID = "gmem_" + ulid.Make().String()
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO group_memories (id, group_id, body, source, created_at_ms) VALUES (?,?,?,?,?)`,
		m.ID, m.GroupID, m.Body, m.Source, ms(m.CreatedAt))
	return err
}

// ListGroupMemories returns a group's newest lessons first.
func (s *Store) ListGroupMemories(ctx context.Context, groupID string, limit int) ([]*domain.GroupMemory, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, group_id, body, source, created_at_ms FROM group_memories
		WHERE group_id = ? ORDER BY created_at_ms DESC, id DESC LIMIT ?`, groupID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.GroupMemory
	for rows.Next() {
		var m domain.GroupMemory
		var created int64
		if err := rows.Scan(&m.ID, &m.GroupID, &m.Body, &m.Source, &created); err != nil {
			return nil, err
		}
		m.CreatedAt = fromMS(created)
		out = append(out, &m)
	}
	return out, rows.Err()
}

// DeleteGroupMemory forgets one lesson.
func (s *Store) DeleteGroupMemory(ctx context.Context, groupID, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM group_memories WHERE group_id = ? AND id = ?`, groupID, id)
	return err
}

// groupRunState is the part of a group run kept as JSON: it changes shape
// with the plan and is only read whole.
type groupRunState struct {
	AutomationID string                   `json:"automationId,omitempty"`
	Revision     string                   `json:"revision,omitempty"`
	Phase        string                   `json:"phase"`
	Round        int                      `json:"round"`
	Repo         string                   `json:"repo,omitempty"`
	Sequential   bool                     `json:"sequential,omitempty"`
	Assignments  []domain.GroupAssignment `json:"assignments,omitempty"`
	PlanRunID    string                   `json:"planRunId,omitempty"`
	ReviewRunID  string                   `json:"reviewRunId,omitempty"`
	SummaryRunID string                   `json:"summaryRunId,omitempty"`
	Feedback     string                   `json:"feedback,omitempty"`
	Error        string                   `json:"error,omitempty"`
	Kind         string                   `json:"kind,omitempty"`
	GateID       string                   `json:"gateId,omitempty"`
	WorktreeRun  string                   `json:"worktreeRunId,omitempty"`
	Flow         domain.GroupFlow         `json:"flow"`
	Step         int                      `json:"step,omitempty"`
	Planned      []domain.GroupAssignment `json:"planned,omitempty"`
	PublishJob   string                   `json:"publishJobId,omitempty"`
	PullRequest  string                   `json:"pullRequest,omitempty"`
	PublishError string                   `json:"publishError,omitempty"`
	ApprovalNote string                   `json:"approvalNote,omitempty"`
	HandoffJob   string                   `json:"handoffJobId,omitempty"`
	Spec         *domain.Flow             `json:"spec,omitempty"`
	Slots        map[string]string        `json:"slots,omitempty"`
}

func groupRunStateOf(r *domain.GroupRun) string {
	raw, _ := json.Marshal(groupRunState{
		AutomationID: r.AutomationID, Revision: r.Revision, Phase: r.Phase, Round: r.Round, Repo: r.Repo, Sequential: r.Sequential, Assignments: r.Assignments,
		PlanRunID: r.PlanRunID, ReviewRunID: r.ReviewRunID, SummaryRunID: r.SummaryRunID, Feedback: r.Feedback, Error: r.Error, Kind: r.Kind, GateID: r.GateID, WorktreeRun: r.WorktreeRunID,
		Flow: r.Flow, Step: r.Step, Planned: r.Planned,
		PublishJob: r.PublishJobID, PullRequest: r.PullRequest, PublishError: r.PublishError,
		ApprovalNote: r.ApprovalNote, HandoffJob: r.HandoffJobID,
		Spec: r.Spec, Slots: r.Slots,
	})
	return string(raw)
}

// CreateGroupRun inserts a group run.
func (s *Store) CreateGroupRun(ctx context.Context, r *domain.GroupRun) error {
	return insertGroupRun(ctx, s.db, r)
}

// CreateGroupRunForAutomation admits a group run only if the automation still
// belongs to the connection that selected the event, under the automation
// row lock shared with binding takeover.
func (s *Store) CreateGroupRunForAutomation(ctx context.Context, r *domain.GroupRun, expectedConnectionID, claimKey, claimToken string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Best-effort rollback after a failed insert or commit.
	defer func() { _ = tx.Rollback() }()
	if err := lockAutomationForRun(ctx, tx, r.AutomationID); err != nil {
		return err
	}
	if err := verifyAutomationConnection(ctx, tx, r.AutomationID, expectedConnectionID, true); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET assignee_group_id = ?, assignee_agent_id = '',
		assignee_member_id = CASE WHEN origin = 'local' OR provider = 'local' THEN '' ELSE assignee_member_id END,
		assignee = CASE WHEN origin = 'local' OR provider = 'local' THEN '' ELSE assignee END,
		updated_at_ms = ? WHERE id = ?`, r.GroupID, ms(time.Now()), r.TaskID); err != nil {
		return err
	}
	if err := insertGroupRun(ctx, tx, r); err != nil {
		return err
	}
	if err := acceptAutomationClaim(ctx, tx, claimKey, claimToken, r.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func insertGroupRun(ctx context.Context, exec sqlExecer, r *domain.GroupRun) error {
	if r.ID == "" {
		r.ID = "grun_" + ulid.Make().String()
	}
	now := time.Now().UTC()
	r.CreatedAt, r.UpdatedAt = now, now
	_, err := exec.ExecContext(ctx, `INSERT INTO group_runs (id, workspace_id, group_id, task_id, status, state_json, created_at_ms, updated_at_ms)
		VALUES (?,?,?,?,?,?,?,?)`, r.ID, r.WorkspaceID, r.GroupID, r.TaskID, r.Status, groupRunStateOf(r), ms(now), ms(now))
	return err
}

// UpdateGroupRun saves a group run's status and state.
func (s *Store) UpdateGroupRun(ctx context.Context, r *domain.GroupRun) error {
	r.UpdatedAt = time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `UPDATE group_runs SET status = ?, state_json = ?, updated_at_ms = ? WHERE id = ?`,
		r.Status, groupRunStateOf(r), ms(r.UpdatedAt), r.ID)
	return err
}

const groupRunColumns = `id, workspace_id, group_id, task_id, status, state_json, created_at_ms, updated_at_ms`

func scanGroupRun(row interface{ Scan(...any) error }) (*domain.GroupRun, error) {
	var r domain.GroupRun
	var state string
	var created, updated int64
	if err := row.Scan(&r.ID, &r.WorkspaceID, &r.GroupID, &r.TaskID, &r.Status, &state, &created, &updated); err != nil {
		return nil, err
	}
	var st groupRunState
	if err := json.Unmarshal([]byte(state), &st); err != nil {
		return nil, fmt.Errorf("group run %s state: %w", r.ID, err)
	}
	r.Phase, r.Round, r.Repo, r.Sequential, r.Assignments = st.Phase, st.Round, st.Repo, st.Sequential, st.Assignments
	r.AutomationID = st.AutomationID
	r.Revision = st.Revision
	r.PlanRunID, r.ReviewRunID, r.SummaryRunID, r.Feedback, r.Error = st.PlanRunID, st.ReviewRunID, st.SummaryRunID, st.Feedback, st.Error
	r.Kind, r.GateID, r.WorktreeRunID = st.Kind, st.GateID, st.WorktreeRun
	r.Flow, r.Step, r.Planned = st.Flow, st.Step, st.Planned
	r.PublishJobID, r.PullRequest, r.PublishError = st.PublishJob, st.PullRequest, st.PublishError
	r.ApprovalNote, r.HandoffJobID = st.ApprovalNote, st.HandoffJob
	r.Spec, r.Slots = st.Spec, st.Slots
	if r.Assignments == nil {
		r.Assignments = []domain.GroupAssignment{}
	}
	r.CreatedAt, r.UpdatedAt = fromMS(created), fromMS(updated)
	return &r, nil
}

// GetGroupRun returns one group run or nil.
func (s *Store) GetGroupRun(ctx context.Context, id string) (*domain.GroupRun, error) {
	r, err := scanGroupRun(s.db.QueryRowContext(ctx, `SELECT `+groupRunColumns+` FROM group_runs WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

// ListGroupRuns returns group runs of a task (newest first), or every run
// with a status when taskID is empty.
func (s *Store) ListGroupRuns(ctx context.Context, taskID, status string) ([]*domain.GroupRun, error) {
	q := `SELECT ` + groupRunColumns + ` FROM group_runs WHERE 1=1`
	var args []any
	if taskID != "" {
		q += ` AND task_id = ?`
		args = append(args, taskID)
	}
	if status != "" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY created_at_ms DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.GroupRun
	for rows.Next() {
		r, err := scanGroupRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
