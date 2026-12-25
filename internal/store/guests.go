package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

const guestColumns = `g.id, g.workspace_id, g.name, g.role, g.created_by, g.invite_expires_at_ms, g.expires_at_ms,
	g.device_name, g.joined_at_ms, g.last_used_ms, g.revoked_at_ms, g.created_at_ms, g.unisolated`

// liveGuest is what an invitation or a credential needs to still count: not
// revoked, not past its end, and in a workspace that is running.
const liveGuest = `g.revoked_at_ms IS NULL AND g.expires_at_ms > ? AND EXISTS
	(SELECT 1 FROM workspaces w WHERE w.id = g.workspace_id AND w.disabled_at_ms = 0)`

func scanGuest(row interface{ Scan(...any) error }) (*domain.Guest, error) {
	var g domain.Guest
	var inviteExpires, expires, created int64
	var joined, used, revoked sql.NullInt64
	if err := row.Scan(&g.ID, &g.WorkspaceID, &g.Name, &g.Role, &g.CreatedBy, &inviteExpires, &expires,
		&g.DeviceName, &joined, &used, &revoked, &created, &g.Unisolated); err != nil {
		return nil, err
	}
	at := func(v sql.NullInt64) *time.Time {
		if !v.Valid {
			return nil
		}
		t := time.UnixMilli(v.Int64).UTC()
		return &t
	}
	g.InviteExpiresAt = time.UnixMilli(inviteExpires).UTC()
	g.ExpiresAt = time.UnixMilli(expires).UTC()
	g.CreatedAt = time.UnixMilli(created).UTC()
	g.JoinedAt, g.LastUsedAt, g.RevokedAt = at(joined), at(used), at(revoked)
	return &g, nil
}

// CreateGuest stores an invitation by the hash of its secret.
func (s *Store) CreateGuest(ctx context.Context, g *domain.Guest, inviteHash string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO guests
		(id, workspace_id, name, role, created_by, invite_hash, invite_expires_at_ms, expires_at_ms, created_at_ms, unisolated)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ID, g.WorkspaceID, g.Name, g.Role, g.CreatedBy, inviteHash, ms(g.InviteExpiresAt), ms(g.ExpiresAt), ms(g.CreatedAt), boolInt(g.Unisolated))
	if err != nil {
		return fmt.Errorf("create guest: %w", err)
	}
	return nil
}

// GuestUnisolated reports whether the owner lets a guest's agents work
// without a sandbox.
func (s *Store) GuestUnisolated(ctx context.Context, id string) (bool, error) {
	var on bool
	err := s.db.QueryRowContext(ctx, `SELECT unisolated FROM guests WHERE id = ?`, id).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read guest: %w", err)
	}
	return on, nil
}

// ListGuests returns a workspace's guests, newest first, ended ones included.
func (s *Store) ListGuests(ctx context.Context, workspaceID string) ([]*domain.Guest, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+guestColumns+` FROM guests g
		WHERE g.workspace_id = ? ORDER BY g.created_at_ms DESC, g.id DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list guests: %w", err)
	}
	defer rows.Close()
	out := []*domain.Guest{}
	for rows.Next() {
		g, err := scanGuest(rows)
		if err != nil {
			return nil, fmt.Errorf("list guests: %w", err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// OpenInvitation returns the guest an unused invitation is for, or
// ErrNotFound. Looking does not use it up.
func (s *Store) OpenInvitation(ctx context.Context, inviteHash string, now time.Time) (*domain.Guest, error) {
	g, err := scanGuest(s.db.QueryRowContext(ctx, `SELECT `+guestColumns+` FROM guests g
		WHERE g.invite_hash = ? AND g.joined_at_ms IS NULL AND g.invite_expires_at_ms > ? AND `+liveGuest,
		inviteHash, ms(now), ms(now)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("open invitation: %w", err)
	}
	return g, nil
}

// AcceptInvitation exchanges an unused invitation for a device credential.
// One statement decides and answers, so two devices cannot both use the
// invitation, and it is not spent without the credential being returned.
func (s *Store) AcceptInvitation(ctx context.Context, inviteHash, tokenHash, deviceName string, now time.Time) (*domain.Guest, error) {
	g, err := scanGuest(s.db.QueryRowContext(ctx, `UPDATE guests AS g SET token_hash = ?, device_name = ?, joined_at_ms = ?
		WHERE g.invite_hash = ? AND g.joined_at_ms IS NULL AND g.invite_expires_at_ms > ? AND `+liveGuest+`
		RETURNING `+strings.ReplaceAll(guestColumns, "g.", ""),
		tokenHash, deviceName, ms(now), inviteHash, ms(now), ms(now)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("accept invitation: %w", err)
	}
	return g, nil
}

// GuestByToken returns the guest a device credential belongs to while its
// access lasts, or ErrNotFound.
func (s *Store) GuestByToken(ctx context.Context, tokenHash string, now time.Time) (*domain.Guest, error) {
	g, err := scanGuest(s.db.QueryRowContext(ctx, `SELECT `+guestColumns+` FROM guests g
		WHERE g.token_hash = ? AND `+liveGuest, tokenHash, ms(now)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find guest: %w", err)
	}
	// Once a minute is precise enough to show, and spares a write per request.
	if g.LastUsedAt == nil || now.Sub(*g.LastUsedAt) > time.Minute {
		// The time is only shown to the owner, so failing to save it must not
		// refuse the guest.
		_, _ = s.db.ExecContext(ctx, `UPDATE guests SET last_used_ms = ? WHERE id = ?`, ms(now), g.ID)
	}
	return g, nil
}

// RevokeGuest ends an invitation or a guest's access at once.
func (s *Store) RevokeGuest(ctx context.Context, workspaceID, id string, now time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE guests SET revoked_at_ms = ?
		WHERE id = ? AND workspace_id = ? AND revoked_at_ms IS NULL`, ms(now), id, workspaceID)
	if err != nil {
		return fmt.Errorf("revoke guest: %w", err)
	}
	if n, err := result.RowsAffected(); err != nil {
		return fmt.Errorf("revoke guest: %w", err)
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// GuestLive reports whether a guest's access still lasts.
func (s *Store) GuestLive(ctx context.Context, id string, now time.Time) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM guests g WHERE g.id = ? AND `+liveGuest, id, ms(now)).Scan(&n); err != nil {
		return false, fmt.Errorf("check guest: %w", err)
	}
	return n > 0, nil
}

// ActiveRunsBy lists the runs an actor started that have not ended.
func (s *Store) ActiveRunsBy(ctx context.Context, actor string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM runs WHERE created_by = ? AND status NOT IN (?, ?, ?)`,
		actor, string(domain.RunSucceeded), string(domain.RunFailed), string(domain.RunCancelled))
	if err != nil {
		return nil, fmt.Errorf("list active runs: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("list active runs: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CountRunsBy counts the runs an actor started since a time.
func (s *Store) CountRunsBy(ctx context.Context, actor string, since time.Time) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs WHERE created_by = ? AND created_at_ms >= ?`, actor, ms(since)).Scan(&n); err != nil {
		return 0, fmt.Errorf("count runs: %w", err)
	}
	return n, nil
}
