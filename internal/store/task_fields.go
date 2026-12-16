package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// FieldLabelPrefix maps a structured field key to its legacy label prefix.
type FieldLabelPrefix struct {
	Key    string
	Prefix string
}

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

// ReconcileTaskFieldLabels rebuilds derived "prefix:value" labels from the
// current labels and structured fields under the task lock. Changed keys use
// their projection (so a clear removes the old label); unchanged keys fall
// back to legacy labels for tasks that predate structured projection.
func (s *Store) ReconcileTaskFieldLabels(ctx context.Context, taskID string, schema []FieldLabelPrefix, changed map[string]bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockTaskRow(ctx, tx, taskID); err != nil {
		return err
	}
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT labels FROM tasks WHERE id = ?`, taskID).Scan(&raw); err != nil {
		return err
	}
	var labels []string
	_ = json.Unmarshal([]byte(raw), &labels)
	rows, err := tx.QueryContext(ctx, `SELECT key, value FROM task_fields WHERE task_id = ? ORDER BY key, value`, taskID)
	if err != nil {
		return err
	}
	projection := map[string][]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			_ = rows.Close()
			return err
		}
		projection[key] = append(projection[key], value)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	matches := func(label, prefix string) bool {
		return prefix != "" && strings.HasPrefix(strings.ToLower(label), strings.ToLower(prefix))
	}
	kept := make([]string, 0, len(labels))
	for _, label := range labels {
		derived := false
		for _, field := range schema {
			if matches(label, field.Prefix) {
				derived = true
				break
			}
		}
		if !derived {
			kept = append(kept, label)
		}
	}
	for _, field := range schema {
		if field.Prefix == "" {
			continue
		}
		values := projection[field.Key]
		if len(values) == 0 && !changed[field.Key] {
			for _, label := range labels {
				if matches(label, field.Prefix) && len(label) > len(field.Prefix) {
					values = append(values, label[len(field.Prefix):])
				}
			}
		}
		for _, value := range values {
			if value != "" {
				kept = append(kept, field.Prefix+value)
			}
		}
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET labels = ?, updated_at_ms = ? WHERE id = ?`,
		string(out), ms(time.Now()), taskID); err != nil {
		return err
	}
	return tx.Commit()
}
