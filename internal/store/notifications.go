package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (s *Store) CreateNotification(ctx context.Context, n *domain.Notification) error {
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO notifications(id, workspace_id, type, title, body, link, user_id, dedupe_key, read_at_ms, created_at_ms)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		n.ID, n.WorkspaceID, n.Type, n.Title, n.Body, n.Link, n.UserID, n.DedupeKey, 0, ms(n.CreatedAt))
	return err
}

// OpenNotification records n, folding it into the notification that holds
// the same DedupeKey. fresh reports whether a person has not yet been told:
// the key is new, or its notification had been read. A repeat of an unread
// notification only refreshes it, so callers send chat messages on fresh.
func (s *Store) OpenNotification(ctx context.Context, n *domain.Notification) (fresh bool, err error) {
	if n.DedupeKey == "" {
		return true, s.CreateNotification(ctx, n)
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var (
		id     string
		readAt int64
	)
	err = tx.QueryRowContext(ctx, `SELECT id, read_at_ms FROM notifications WHERE dedupe_key = ?`, n.DedupeKey).Scan(&id, &readAt)
	switch {
	case err == sql.ErrNoRows:
		_, err = tx.ExecContext(ctx, `INSERT INTO notifications(id, workspace_id, type, title, body, link, user_id, dedupe_key, read_at_ms, created_at_ms)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			n.ID, n.WorkspaceID, n.Type, n.Title, n.Body, n.Link, n.UserID, n.DedupeKey, 0, ms(n.CreatedAt))
		fresh = true
	case err != nil:
		return false, fmt.Errorf("find notification: %w", err)
	default:
		n.ID = id
		_, err = tx.ExecContext(ctx, `UPDATE notifications SET workspace_id = ?, type = ?, title = ?, body = ?, link = ?, user_id = ?,
			read_at_ms = 0, created_at_ms = ? WHERE id = ?`,
			n.WorkspaceID, n.Type, n.Title, n.Body, n.Link, n.UserID, ms(n.CreatedAt), id)
		fresh = readAt != 0
	}
	if err != nil {
		return false, fmt.Errorf("open notification: %w", err)
	}
	return fresh, tx.Commit()
}

// CloseNotification marks the notification under key read, so it leaves
// the attention list; the next event under the key opens it again.
func (s *Store) CloseNotification(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE notifications SET read_at_ms = ? WHERE dedupe_key = ? AND read_at_ms = 0`, ms(time.Now()), key)
	return err
}

// CloseNotificationsWithPrefix marks every unread notification whose dedupe
// key starts with prefix as read.
func (s *Store) CloseNotificationsWithPrefix(ctx context.Context, prefix string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE notifications SET read_at_ms = ? WHERE dedupe_key LIKE ? ESCAPE '\' AND read_at_ms = 0`,
		ms(time.Now()), escapeLike(prefix)+"%")
	return err
}

// ListNotifications returns one page of notifications in the workspaces,
// newest first, of the given types only when there are any.
// user sees notifications addressed to them and those addressed to no one.
func (s *Store) ListNotifications(ctx context.Context, workspaces []string, user string, unreadOnly bool, p Page, types ...string) ([]*domain.Notification, string, error) {
	var args []any
	where := []string{inClause("workspace_id", workspaces, &args), "(user_id = '' OR user_id = ?)"}
	args = append(args, user)
	if len(types) > 0 {
		where = append(where, inClause("type", types, &args))
	}
	if unreadOnly {
		where = append(where, "read_at_ms = 0")
	}
	order, limit, err := p.keyset("created_at_ms", "id", 50, 200, &where, &args)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, type, title, body, link, user_id, read_at_ms, created_at_ms FROM notifications WHERE `+
		strings.Join(where, " AND ")+order, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()
	var out []*domain.Notification
	for rows.Next() {
		var (
			n       domain.Notification
			readAt  int64
			created int64
		)
		if err := rows.Scan(&n.ID, &n.WorkspaceID, &n.Type, &n.Title, &n.Body, &n.Link, &n.UserID, &readAt, &created); err != nil {
			return nil, "", err
		}
		n.CreatedAt = fromMS(created)
		if readAt > 0 {
			at := fromMS(readAt)
			n.ReadAt = &at
		}
		out = append(out, &n)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	out, next := paged(out, limit, func(n *domain.Notification) (int64, string) { return ms(n.CreatedAt), n.ID })
	return out, next, nil
}

func (s *Store) MarkNotificationRead(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE notifications SET read_at_ms = ? WHERE id = ? AND read_at_ms = 0`, ms(time.Now()), id)
	return err
}

// MarkAllNotificationsRead marks a workspace's notifications of the given
// types read.
func (s *Store) MarkAllNotificationsRead(ctx context.Context, workspaceID string, types ...string) error {
	args := []any{ms(time.Now()), workspaceID}
	_, err := s.db.ExecContext(ctx, `UPDATE notifications SET read_at_ms = ? WHERE workspace_id = ? AND read_at_ms = 0 AND `+inClause("type", types, &args), args...)
	return err
}
