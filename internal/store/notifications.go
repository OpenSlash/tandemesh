package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (s *Store) CreateNotification(ctx context.Context, n *domain.Notification) error {
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO notifications(id, workspace_id, type, title, body, link, read_at_ms, created_at_ms)
		VALUES(?,?,?,?,?,?,?,?)`,
		n.ID, n.WorkspaceID, n.Type, n.Title, n.Body, n.Link, 0, ms(n.CreatedAt))
	return err
}

// ListNotifications returns one page of notifications in the workspaces,
// newest first.
func (s *Store) ListNotifications(ctx context.Context, workspaces []string, unreadOnly bool, p Page) ([]*domain.Notification, string, error) {
	var args []any
	where := []string{inClause("workspace_id", workspaces, &args)}
	if unreadOnly {
		where = append(where, "read_at_ms = 0")
	}
	order, limit, err := p.keyset("created_at_ms", "id", 50, 200, &where, &args)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, type, title, body, link, read_at_ms, created_at_ms FROM notifications WHERE `+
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
		if err := rows.Scan(&n.ID, &n.WorkspaceID, &n.Type, &n.Title, &n.Body, &n.Link, &readAt, &created); err != nil {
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

func (s *Store) MarkAllNotificationsRead(ctx context.Context, workspaceID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE notifications SET read_at_ms = ? WHERE workspace_id = ? AND read_at_ms = 0`, ms(time.Now()), workspaceID)
	return err
}
