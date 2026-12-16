package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// lockTaskRow serializes concurrent field replacements for one task on both
// SQLite and PostgreSQL. An update of the task row takes the row lock on
// PostgreSQL; on SQLite it takes the database write lock.
func lockTaskRow(ctx context.Context, tx *sql.Tx, taskID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE tasks SET updated_at_ms = updated_at_ms WHERE id = ?`, taskID)
	return err
}

// ReplaceTaskFields replaces the structured field projection for a task.
func (s *Store) ReplaceTaskFields(ctx context.Context, taskID, provider string, fields map[string][]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockTaskRow(ctx, tx, taskID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM task_fields WHERE task_id = ?`, taskID); err != nil {
		return err
	}
	for key, values := range fields {
		for _, value := range values {
			if _, err := tx.ExecContext(ctx, `INSERT INTO task_fields(task_id, provider, key, value)
				VALUES (?,?,?,?)`, taskID, provider, key, value); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// MergeTaskFields replaces only the keys present in fields, leaving the rest
// of the projection (for example Jira custom fields) intact. Empty fields is a
// no-op, so an event that does not carry structured fields cannot erase them.
func (s *Store) MergeTaskFields(ctx context.Context, taskID, provider string, fields map[string][]string) error {
	if len(fields) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockTaskRow(ctx, tx, taskID); err != nil {
		return err
	}
	for key, values := range fields {
		if _, err := tx.ExecContext(ctx, `DELETE FROM task_fields WHERE task_id = ? AND key = ?`, taskID, key); err != nil {
			return err
		}
		for _, value := range values {
			if _, err := tx.ExecContext(ctx, `INSERT INTO task_fields(task_id, provider, key, value)
				VALUES (?,?,?,?)`, taskID, provider, key, value); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// SyncTaskFields replaces the provider-managed field keys while preserving
// other keys (such as custom fields). managed lists the schema keys the
// provider owns; keys present in fields are also replaced, including clearing a
// key when its value list is empty.
func (s *Store) SyncTaskFields(ctx context.Context, taskID, provider string, managed []string, fields map[string][]string) error {
	keys := map[string]bool{}
	for _, key := range managed {
		if key != "" {
			keys[key] = true
		}
	}
	for key := range fields {
		keys[key] = true
	}
	if len(keys) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockTaskRow(ctx, tx, taskID); err != nil {
		return err
	}
	placeholders := make([]string, 0, len(keys))
	args := []any{taskID}
	for key := range keys {
		placeholders = append(placeholders, "?")
		args = append(args, key)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM task_fields WHERE task_id = ? AND key IN (`+strings.Join(placeholders, ",")+`)`, args...); err != nil {
		return err
	}
	for key, values := range fields {
		for _, value := range values {
			if _, err := tx.ExecContext(ctx, `INSERT INTO task_fields(task_id, provider, key, value)
				VALUES (?,?,?,?)`, taskID, provider, key, value); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// ListTaskFields returns the structured fields for a task.
func (s *Store) ListTaskFields(ctx context.Context, taskID string) ([]*domain.TaskField, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT task_id, provider, key, value FROM task_fields
		WHERE task_id = ? ORDER BY key, value`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.TaskField
	for rows.Next() {
		var item domain.TaskField
		if err := rows.Scan(&item.TaskID, &item.Provider, &item.Key, &item.Value); err != nil {
			return nil, err
		}
		out = append(out, &item)
	}
	return out, rows.Err()
}
