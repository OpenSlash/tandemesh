package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (s *Store) CreateAuditLog(ctx context.Context, a *domain.AuditLog) error {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_logs(id, workspace_id, actor, action, resource, detail, created_at_ms)
		VALUES(?,?,?,?,?,?,?)`, a.ID, a.WorkspaceID, a.Actor, a.Action, a.Resource, a.Detail, ms(a.CreatedAt))
	return err
}

func (s *Store) ListAuditLogs(ctx context.Context, workspaceID string, p Page) ([]*domain.AuditLog, string, error) {
	where := []string{"workspace_id = ?"}
	args := []any{workspaceID}
	order, limit, err := p.keyset("created_at_ms", "id", 100, 500, &where, &args)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, actor, action, resource, detail, created_at_ms
		FROM audit_logs WHERE `+strings.Join(where, " AND ")+order, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()
	var out []*domain.AuditLog
	for rows.Next() {
		var (
			a       domain.AuditLog
			created int64
		)
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.Actor, &a.Action, &a.Resource, &a.Detail, &created); err != nil {
			return nil, "", err
		}
		a.CreatedAt = fromMS(created)
		out = append(out, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	out, next := paged(out, limit, func(a *domain.AuditLog) (int64, string) { return ms(a.CreatedAt), a.ID })
	return out, next, nil
}
