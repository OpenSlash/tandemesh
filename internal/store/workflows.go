package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (s *Store) CreateWorkflow(ctx context.Context, wf *domain.Workflow) error {
	if wf.ID == "" {
		wf.ID = "wf_" + ulid.Make().String()
	}
	now := time.Now().UTC()
	if wf.CreatedAt.IsZero() {
		wf.CreatedAt = now
	}
	wf.UpdatedAt = now
	nodes, _ := json.Marshal(wf.Nodes)
	_, err := s.db.ExecContext(ctx, `INSERT INTO workflows (id, workspace_id, name, description, nodes_json, created_at_ms, updated_at_ms)
		VALUES (?,?,?,?,?,?,?)`, wf.ID, wf.WorkspaceID, wf.Name, wf.Description, string(nodes), ms(wf.CreatedAt), ms(wf.UpdatedAt))
	return err
}

func (s *Store) UpdateWorkflow(ctx context.Context, wf *domain.Workflow) error {
	wf.UpdatedAt = time.Now().UTC()
	nodes, _ := json.Marshal(wf.Nodes)
	_, err := s.db.ExecContext(ctx, `UPDATE workflows SET name = ?, description = ?, nodes_json = ?, updated_at_ms = ? WHERE id = ?`,
		wf.Name, wf.Description, string(nodes), ms(wf.UpdatedAt), wf.ID)
	return err
}

func (s *Store) DeleteWorkflow(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM workflows WHERE id = ?`, id)
	return err
}
func (s *Store) GetWorkflow(ctx context.Context, id string) (*domain.Workflow, error) {
	var wf domain.Workflow
	var nodes string
	var created, updated int64
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, name, description, nodes_json, created_at_ms, updated_at_ms FROM workflows WHERE id = ?`, id).
		Scan(&wf.ID, &wf.WorkspaceID, &wf.Name, &wf.Description, &nodes, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(nodes), &wf.Nodes)
	wf.CreatedAt = fromMS(created)
	wf.UpdatedAt = fromMS(updated)
	return &wf, nil
}

func (s *Store) ListWorkflows(ctx context.Context, workspaceID string) ([]*domain.Workflow, error) {
	q := `SELECT id, workspace_id, name, description, nodes_json, created_at_ms, updated_at_ms FROM workflows`
	args := []any{}
	if workspaceID != "" {
		q += " WHERE workspace_id = ?"
		args = append(args, workspaceID)
	}
	q += " ORDER BY updated_at_ms DESC"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Workflow
	for rows.Next() {
		var wf domain.Workflow
		var nodes string
		var created, updated int64
		if err := rows.Scan(&wf.ID, &wf.WorkspaceID, &wf.Name, &wf.Description, &nodes, &created, &updated); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(nodes), &wf.Nodes)
		wf.CreatedAt = fromMS(created)
		wf.UpdatedAt = fromMS(updated)
		out = append(out, &wf)
	}
	return out, rows.Err()
}

func (s *Store) CreateWorkflowRun(ctx context.Context, run *domain.WorkflowRun) error {
	if run.ID == "" {
		run.ID = "wfr_" + ulid.Make().String()
	}
	now := time.Now().UTC()
	if run.CreatedAt.IsZero() {
		run.CreatedAt = now
	}
	run.UpdatedAt = now
	nodes, _ := json.Marshal(run.Nodes)
	definition, _ := json.Marshal(run.Definition)
	_, err := s.db.ExecContext(ctx, `INSERT INTO workflow_runs (id, workflow_id, workspace_id, task_id, status, current_node, nodes_json, definition_json, error, created_at_ms, updated_at_ms)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, run.ID, run.WorkflowID, run.WorkspaceID, run.TaskID, run.Status, run.CurrentNode, string(nodes), string(definition), run.Error, ms(run.CreatedAt), ms(run.UpdatedAt))
	return err
}

func (s *Store) UpdateWorkflowRun(ctx context.Context, run *domain.WorkflowRun) error {
	run.UpdatedAt = time.Now().UTC()
	nodes, _ := json.Marshal(run.Nodes)
	definition, _ := json.Marshal(run.Definition)
	_, err := s.db.ExecContext(ctx, `UPDATE workflow_runs SET status = ?, current_node = ?, nodes_json = ?, definition_json = ?, error = ?, updated_at_ms = ? WHERE id = ?`,
		run.Status, run.CurrentNode, string(nodes), string(definition), run.Error, ms(run.UpdatedAt), run.ID)
	return err
}

func (s *Store) GetWorkflowRun(ctx context.Context, id string) (*domain.WorkflowRun, error) {
	var run domain.WorkflowRun
	var nodes, definition string
	var created, updated int64
	err := s.db.QueryRowContext(ctx, `SELECT id, workflow_id, workspace_id, task_id, status, current_node, nodes_json, definition_json, error, created_at_ms, updated_at_ms FROM workflow_runs WHERE id = ?`, id).
		Scan(&run.ID, &run.WorkflowID, &run.WorkspaceID, &run.TaskID, &run.Status, &run.CurrentNode, &nodes, &definition, &run.Error, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(nodes), &run.Nodes)
	_ = json.Unmarshal([]byte(definition), &run.Definition)
	run.CreatedAt = fromMS(created)
	run.UpdatedAt = fromMS(updated)
	return &run, nil
}

func (s *Store) ListWorkflowRuns(ctx context.Context, workspaceID, taskID string, p Page) ([]*domain.WorkflowRun, string, error) {
	where := []string{"1 = 1"}
	args := []any{}
	if workspaceID != "" {
		where = append(where, "workspace_id = ?")
		args = append(args, workspaceID)
	}
	if taskID != "" {
		where = append(where, "task_id = ?")
		args = append(args, taskID)
	}
	order, limit, err := p.keyset("created_at_ms", "id", 50, 200, &where, &args)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workflow_id, workspace_id, task_id, status, current_node, nodes_json, definition_json, error, created_at_ms, updated_at_ms
		FROM workflow_runs WHERE `+strings.Join(where, " AND ")+order, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list workflow runs: %w", err)
	}
	defer rows.Close()
	var out []*domain.WorkflowRun
	for rows.Next() {
		var run domain.WorkflowRun
		var nodes, definition string
		var created, updated int64
		if err := rows.Scan(&run.ID, &run.WorkflowID, &run.WorkspaceID, &run.TaskID, &run.Status, &run.CurrentNode, &nodes, &definition, &run.Error, &created, &updated); err != nil {
			return nil, "", err
		}
		// A run whose stored JSON no longer parses still lists; its detail
		// view reports the problem.
		_ = json.Unmarshal([]byte(nodes), &run.Nodes)
		_ = json.Unmarshal([]byte(definition), &run.Definition)
		run.CreatedAt = fromMS(created)
		run.UpdatedAt = fromMS(updated)
		out = append(out, &run)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	out, next := paged(out, limit, func(r *domain.WorkflowRun) (int64, string) { return ms(r.CreatedAt), r.ID })
	return out, next, nil
}
