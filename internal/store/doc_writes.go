package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// CreateDocWrite records a document an agent asked to write.
func (s *Store) CreateDocWrite(ctx context.Context, w *domain.DocWrite) error {
	now := time.Now().UTC()
	w.CreatedAt, w.UpdatedAt = now, now
	_, err := s.db.ExecContext(ctx, `INSERT INTO doc_writes
		(id, workspace_id, run_id, connection_id, provider, action, target, title, body, status,
		 approval_id, url, error, created_at_ms, updated_at_ms)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		w.ID, w.WorkspaceID, w.RunID, w.ConnectionID, w.Provider, w.Action, w.Target, w.Title, w.Body,
		w.Status, w.ApprovalID, w.URL, w.Error, ms(now), ms(now))
	if err != nil {
		return fmt.Errorf("create doc write: %w", err)
	}
	return nil
}

// FinishDocWrite moves a write out of from to its outcome. It reports false
// when the write was no longer in from, so one decision writes once.
func (s *Store) FinishDocWrite(ctx context.Context, id, from, status, link, errText string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE doc_writes SET status = ?, url = ?, error = ?, updated_at_ms = ?
		WHERE id = ? AND status = ?`, status, link, errText, ms(time.Now()), id, from)
	if err != nil {
		return false, fmt.Errorf("finish doc write: %w", err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// DocWriteForApproval returns the write an approval decides, or nil.
func (s *Store) DocWriteForApproval(ctx context.Context, approvalID string) (*domain.DocWrite, error) {
	if approvalID == "" {
		return nil, nil
	}
	var (
		w                domain.DocWrite
		created, updated int64
	)
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, run_id, connection_id, provider, action, target,
		title, body, status, approval_id, url, error, created_at_ms, updated_at_ms
		FROM doc_writes WHERE approval_id = ?`, approvalID).Scan(&w.ID, &w.WorkspaceID, &w.RunID, &w.ConnectionID,
		&w.Provider, &w.Action, &w.Target, &w.Title, &w.Body, &w.Status, &w.ApprovalID, &w.URL, &w.Error, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("doc write for approval: %w", err)
	}
	w.CreatedAt, w.UpdatedAt = fromMS(created), fromMS(updated)
	return &w, nil
}
