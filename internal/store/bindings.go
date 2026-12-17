package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// ErrBindingTakeoverActive rejects a binding takeover while one of the
// automations that would follow the binding still has a non-terminal run.
var ErrBindingTakeoverActive = errors.New("binding takeover blocked by an active automation run")

// UpsertBinding stores one resource binding for a connection.
func (s *Store) UpsertBinding(ctx context.Context, b *domain.ResourceBinding) error {
	if b.WorkspaceID == "" {
		b.WorkspaceID = "ws_default"
	}
	if b.Direction == "" {
		b.Direction = "read_write"
	}
	if b.Kind == "" {
		b.Kind = "resource"
	}
	now := time.Now().UTC()
	if b.CreatedAt.IsZero() {
		b.CreatedAt = now
	}
	b.UpdatedAt = now
	// A resource syncs through one connection per workspace, so binding it
	// through another connection takes the existing binding over, keeping
	// its settings unless new ones are given.
	var own *domain.ResourceBinding
	var previous []*domain.ResourceBinding
	rows, err := s.db.QueryContext(ctx, bindingColumns+` FROM resource_bindings
		WHERE workspace_id = ? AND provider = ? AND external_id = ?`,
		b.WorkspaceID, b.Provider, b.ExternalID)
	if err != nil {
		return fmt.Errorf("find bindings to take over: %w", err)
	}
	for rows.Next() {
		other, err := scanBinding(rows)
		if err != nil {
			_ = rows.Close()
			return err
		}
		if other.ConnectionID == b.ConnectionID {
			own = other
		} else {
			previous = append(previous, other)
		}
	}
	_ = rows.Close()
	if own == nil && len(previous) > 0 {
		// The binding keeps its identity, which automations refer to.
		b.ID, b.CreatedAt = previous[0].ID, previous[0].CreatedAt
		if len(b.Settings) == 0 {
			b.Settings = previous[0].Settings
		}
	} else if own != nil {
		b.ID = own.ID
	}
	settings, _ := json.Marshal(b.Settings)
	if b.Settings == nil {
		settings = []byte("{}")
	}
	enabled := 0
	if b.Enabled {
		enabled = 1
	}
	// A binding takeover moves the project to another connection. Event
	// automations created without an explicit connection were pinned to the
	// old one; follow the project to its new connection.
	type automationMove struct {
		id, connectionID, instance string
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Carry pending sync state (including failed issue triggers) to the new
	// connection so takeover does not turn into a fresh baseline.
	for _, prior := range previous {
		if _, err := tx.ExecContext(ctx, `INSERT INTO binding_sync_cursors
			(connection_id, binding_id, cursor_ms, last_synced_at_ms, last_full_ms, last_error, comment_automation_since_ms)
			SELECT ?, binding_id, cursor_ms, last_synced_at_ms, last_full_ms, last_error, comment_automation_since_ms
			FROM binding_sync_cursors WHERE connection_id = ? AND binding_id = ?
			ON CONFLICT(connection_id, binding_id) DO NOTHING`, b.ConnectionID, prior.ConnectionID, b.ID); err != nil {
			return fmt.Errorf("takeover: migrate sync cursor: %w", err)
		}
	}
	for _, other := range previous {
		if _, err := tx.ExecContext(ctx, `DELETE FROM resource_bindings WHERE id = ?`, other.ID); err != nil {
			return fmt.Errorf("take over binding: %w", err)
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO resource_bindings
		(id, workspace_id, connection_id, provider, external_id, name, kind, direction, account_id, settings_json, enabled, created_at_ms, updated_at_ms)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(connection_id, external_id) DO UPDATE SET
			workspace_id = excluded.workspace_id, provider = excluded.provider,
			name = excluded.name, kind = excluded.kind, direction = excluded.direction,
			account_id = excluded.account_id,
			settings_json = excluded.settings_json, enabled = excluded.enabled,
			updated_at_ms = excluded.updated_at_ms`,
		b.ID, b.WorkspaceID, b.ConnectionID, b.Provider, b.ExternalID, b.Name, b.Kind, b.Direction,
		b.AccountID, string(settings), enabled, ms(b.CreatedAt), ms(b.UpdatedAt))
	if err != nil {
		return err
	}
	// Select after locking/replacing the binding rows. Inferred automation
	// saves take the same binding row lock, so a save that raced with this
	// takeover either lands before this read or resolves the new connection.
	var moved []automationMove
	if len(previous) > 0 {
		automations, err := listAutomationsExec(ctx, tx, b.WorkspaceID)
		if err != nil {
			return fmt.Errorf("takeover: list automations: %w", err)
		}
		for _, automation := range automations {
			if automation.Schedule != "" || !automation.ConnectionInferred || automation.Provider != b.Provider || automation.ConnectionID == "" {
				continue
			}
			for _, prior := range previous {
				if automation.ConnectionID != prior.ConnectionID {
					continue
				}
				if automation.Instance == "" || !domain.InstanceCovers(prior.ExternalID, automation.Instance) {
					continue
				}
				// A broader automation (for example the whole owner) still
				// covers resources that remain on the old connection.
				if automation.Instance != prior.ExternalID && domain.InstanceCovers(automation.Instance, prior.ExternalID) {
					continue
				}
				moved = append(moved, automationMove{id: automation.ID, connectionID: automation.ConnectionID, instance: automation.Instance})
				break
			}
		}
	}
	sort.Slice(moved, func(i, j int) bool { return moved[i].id < moved[j].id })
	for _, move := range moved {
		// Lock the automation row and check active runs in the same transaction.
		// Run creation takes the same row lock, so a run cannot be inserted
		// between this check and the move.
		if _, err := tx.ExecContext(ctx, `UPDATE automations SET connection_inferred = connection_inferred WHERE id = ?`, move.id); err != nil {
			return fmt.Errorf("takeover: lock automation %s: %w", move.id, err)
		}
		var active int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs
			WHERE automation_id = ? AND status NOT IN ('succeeded', 'failed', 'cancelled')`, move.id).Scan(&active); err != nil {
			return fmt.Errorf("takeover: check active runs for %s: %w", move.id, err)
		}
		if active > 0 {
			return fmt.Errorf("%w: %s", ErrBindingTakeoverActive, move.id)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE automations SET connection_id = ?
			WHERE id = ? AND connection_id = ? AND provider = ? AND instance = ? AND schedule = '' AND connection_inferred = 1`,
			b.ConnectionID, move.id, move.connectionID, b.Provider, move.instance); err != nil {
			return fmt.Errorf("move automation connection: %w", err)
		}
	}
	return tx.Commit()
}

// ListBindings returns bindings in a workspace, optionally filtered by connection.
func (s *Store) ListBindings(ctx context.Context, workspaceID, connectionID string) ([]*domain.ResourceBinding, error) {
	q := bindingColumns + ` FROM resource_bindings WHERE workspace_id = ?`
	args := []any{workspaceID}
	if connectionID != "" {
		q += ` AND connection_id = ?`
		args = append(args, connectionID)
	}
	q += ` ORDER BY created_at_ms ASC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.ResourceBinding
	for rows.Next() {
		b, err := scanBinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBinding returns one binding or nil.
func (s *Store) GetBinding(ctx context.Context, id string) (*domain.ResourceBinding, error) {
	row := s.db.QueryRowContext(ctx, bindingColumns+` FROM resource_bindings WHERE id = ?`, id)
	b, err := scanBinding(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return b, err
}

// DeleteBinding removes one binding.
func (s *Store) DeleteBinding(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM resource_bindings WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

const bindingColumns = `SELECT id, workspace_id, connection_id, provider, external_id, name, kind, direction, account_id,
	settings_json, enabled, last_synced_at_ms, last_error, created_at_ms, updated_at_ms`

func scanBinding(sc interface{ Scan(...any) error }) (*domain.ResourceBinding, error) {
	var (
		b          domain.ResourceBinding
		settings   string
		enabled    int
		lastSynced sql.NullInt64
		created    int64
		updated    int64
	)
	if err := sc.Scan(&b.ID, &b.WorkspaceID, &b.ConnectionID, &b.Provider, &b.ExternalID, &b.Name,
		&b.Kind, &b.Direction, &b.AccountID, &settings, &enabled, &lastSynced, &b.LastError, &created, &updated); err != nil {
		return nil, err
	}
	b.LastSyncedAt = fromNull(lastSynced)
	b.Settings = map[string]string{}
	_ = json.Unmarshal([]byte(settings), &b.Settings)
	b.Enabled = enabled == 1
	b.CreatedAt = fromMS(created)
	b.UpdatedAt = fromMS(updated)
	return &b, nil
}

// WritebackAllowed reports whether the binding for a work item permits write-back.
// Connections without a matching binding keep the legacy behavior.
func (s *Store) WritebackAllowed(ctx context.Context, provider, connectionID, instance string) bool {
	if instance != "" {
		query := `SELECT direction FROM resource_bindings
			WHERE provider = ? AND external_id = ? AND enabled = 1`
		args := []any{provider, instance}
		if connectionID != "" {
			query += ` AND (connection_id = ? OR connection_id = '')`
			args = append(args, connectionID)
		}
		query += ` LIMIT 1`
		var direction string
		if err := s.db.QueryRowContext(ctx, query, args...).Scan(&direction); err == nil {
			return direction != "read"
		}
	}
	if connectionID != "" {
		var direction string
		if err := s.db.QueryRowContext(ctx, `SELECT sync_direction FROM connections WHERE id = ?`, connectionID).Scan(&direction); err == nil {
			return direction != "read"
		}
	}
	return true
}

// BindingAccountID returns the account configured for a work instance, if any.
func (s *Store) BindingAccountID(ctx context.Context, provider, connectionID, instance string) string {
	if instance == "" {
		return ""
	}
	query := `SELECT account_id FROM resource_bindings WHERE provider = ? AND external_id = ? AND enabled = 1`
	args := []any{provider, instance}
	if connectionID != "" {
		query += ` AND (connection_id = ? OR connection_id = '')`
		args = append(args, connectionID)
	}
	query += ` LIMIT 1`
	var accountID string
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&accountID); err == nil {
		return accountID
	}
	return ""
}

// SetBindingSyncState records the last sync time and error for one binding.
func (s *Store) SetBindingSyncState(ctx context.Context, id string, at time.Time, errText string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE resource_bindings SET last_synced_at_ms = ?, last_error = ?, updated_at_ms = ? WHERE id = ?`,
		ms(at), errText, ms(time.Now()), id)
	return err
}

// FindBinding returns the enabled binding for a provider external resource.
// FindBinding returns the enabled binding for a work item's instance, falling
// back to a parent scope (a Plane workspace binding "acme" covers
// "acme/<project>"); see domain.InstanceCovers.
func (s *Store) FindBinding(ctx context.Context, provider, externalID string) (*domain.ResourceBinding, error) {
	for scope := externalID; scope != ""; {
		row := s.db.QueryRowContext(ctx, bindingColumns+` FROM resource_bindings
			WHERE provider = ? AND external_id = ? AND enabled = 1 ORDER BY updated_at_ms DESC LIMIT 1`, provider, scope)
		binding, err := scanBinding(row)
		if err == nil {
			return binding, nil
		}
		if err != sql.ErrNoRows {
			return nil, err
		}
		i := strings.LastIndex(scope, "/")
		if i < 0 {
			break
		}
		scope = scope[:i]
	}
	return nil, nil
}

// FindBindingForWorkspace finds the enabled binding for a resource inside one
// workspace, so task-scoped writes cannot use another workspace's credentials.
func (s *Store) FindBindingForWorkspace(ctx context.Context, workspaceID, provider, externalID string) (*domain.ResourceBinding, error) {
	for scope := externalID; scope != ""; {
		row := s.db.QueryRowContext(ctx, bindingColumns+` FROM resource_bindings
WHERE workspace_id = ? AND provider = ? AND external_id = ? AND enabled = 1 ORDER BY updated_at_ms DESC LIMIT 1`, workspaceID, provider, scope)
		binding, err := scanBinding(row)
		if err == nil {
			return binding, nil
		}
		if err != sql.ErrNoRows {
			return nil, err
		}
		i := strings.LastIndex(scope, "/")
		if i < 0 {
			break
		}
		scope = scope[:i]
	}
	return nil, nil
}

// ListConnectionBindings returns a connection's bindings in every workspace.
func (s *Store) ListConnectionBindings(ctx context.Context, connectionID string) ([]*domain.ResourceBinding, error) {
	rows, err := s.db.QueryContext(ctx, bindingColumns+` FROM resource_bindings WHERE connection_id = ? ORDER BY created_at_ms ASC`, connectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.ResourceBinding
	for rows.Next() {
		b, err := scanBinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ListAllBindings returns every enabled binding across workspaces.
func (s *Store) ListAllBindings(ctx context.Context) ([]*domain.ResourceBinding, error) {
	rows, err := s.db.QueryContext(ctx, bindingColumns+` FROM resource_bindings WHERE enabled = 1 ORDER BY created_at_ms ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.ResourceBinding
	for rows.Next() {
		b, err := scanBinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
