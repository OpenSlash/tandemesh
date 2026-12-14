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

const flowColumns = `id, workspace_id, name, description, steps_json, created_at_ms, updated_at_ms`

// CreateFlow saves a new flow.
func (s *Store) CreateFlow(ctx context.Context, f *domain.Flow) error {
	if f.ID == "" {
		f.ID = "flow_" + ulid.Make().String()
	}
	steps, err := json.Marshal(f.Steps)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	f.CreatedAt, f.UpdatedAt = now, now
	_, err = s.db.ExecContext(ctx, `INSERT INTO flows (`+flowColumns+`) VALUES (?,?,?,?,?,?,?)`,
		f.ID, f.WorkspaceID, f.Name, f.Description, string(steps), ms(now), ms(now))
	return err
}

// UpdateFlow replaces a flow's name, description and steps.
func (s *Store) UpdateFlow(ctx context.Context, f *domain.Flow) error {
	steps, err := json.Marshal(f.Steps)
	if err != nil {
		return err
	}
	f.UpdatedAt = time.Now().UTC()
	_, err = s.db.ExecContext(ctx, `UPDATE flows SET name = ?, description = ?, steps_json = ?, updated_at_ms = ? WHERE id = ?`,
		f.Name, f.Description, string(steps), ms(f.UpdatedAt), f.ID)
	return err
}

// DeleteFlow removes a flow. Runs keep the steps they copied.
func (s *Store) DeleteFlow(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM flows WHERE id = ?`, id)
	return err
}

// GetFlow returns one flow or nil.
func (s *Store) GetFlow(ctx context.Context, id string) (*domain.Flow, error) {
	f, err := scanFlow(s.db.QueryRowContext(ctx, `SELECT `+flowColumns+` FROM flows WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return f, err
}

// ListFlows returns a workspace's flows by name.
func (s *Store) ListFlows(ctx context.Context, workspaceID string) ([]*domain.Flow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+flowColumns+` FROM flows WHERE workspace_id = ? ORDER BY name, id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*domain.Flow{}
	for rows.Next() {
		f, err := scanFlow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func scanFlow(row interface{ Scan(...any) error }) (*domain.Flow, error) {
	var (
		f                domain.Flow
		steps            string
		created, updated int64
	)
	if err := row.Scan(&f.ID, &f.WorkspaceID, &f.Name, &f.Description, &steps, &created, &updated); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(steps), &f.Steps); err != nil {
		return nil, fmt.Errorf("flow %s steps: %w", f.ID, err)
	}
	f.CreatedAt, f.UpdatedAt = fromMS(created), fromMS(updated)
	return &f, nil
}
