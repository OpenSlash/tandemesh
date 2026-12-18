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
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockWorkspaceScope(ctx, tx, b.WorkspaceID); err != nil {
		return fmt.Errorf("lock workspace for binding: %w", err)
	}
	// Re-read and lock the current binding rows inside the transaction. A
	// concurrent takeover may have moved the resource; in that case recompute
	// from its current owner instead of replacing from a stale snapshot.
	own, previous, err := lockTakeoverBindings(ctx, tx, b)
	if err != nil {
		return err
	}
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
	for _, prior := range previous {
		if err := migrateBindingCursor(ctx, tx, prior.ConnectionID, prior.ID, b.ConnectionID, b.ID); err != nil {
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
	if err := s.reconcileInferredAutomations(ctx, tx, b); err != nil {
		return err
	}
	return tx.Commit()
}

// lockTakeoverBindings reads the bindings for one resource and locks them,
// retrying if another transaction replaced them while we waited for the lock.
func lockTakeoverBindings(ctx context.Context, tx *sql.Tx, b *domain.ResourceBinding) (*domain.ResourceBinding, []*domain.ResourceBinding, error) {
	for attempt := 0; attempt < 4; attempt++ {
		first, err := takeoverBindings(ctx, tx, b)
		if err != nil {
			return nil, nil, fmt.Errorf("find bindings to take over: %w", err)
		}
		if len(first) == 0 {
			return nil, nil, nil
		}
		for _, row := range first {
			if _, err := tx.ExecContext(ctx, `UPDATE resource_bindings SET updated_at_ms = updated_at_ms WHERE id = ?`, row.ID); err != nil {
				return nil, nil, fmt.Errorf("lock binding %s: %w", row.ID, err)
			}
		}
		second, err := takeoverBindings(ctx, tx, b)
		if err != nil {
			return nil, nil, fmt.Errorf("re-read bindings to take over: %w", err)
		}
		if !sameBindingRows(first, second) {
			continue
		}
		var own *domain.ResourceBinding
		var previous []*domain.ResourceBinding
		for _, row := range second {
			if row.ConnectionID == b.ConnectionID {
				own = row
			} else {
				previous = append(previous, row)
			}
		}
		return own, previous, nil
	}
	return nil, nil, fmt.Errorf("binding %s changed concurrently", b.ExternalID)
}

func takeoverBindings(ctx context.Context, tx *sql.Tx, b *domain.ResourceBinding) ([]*domain.ResourceBinding, error) {
	rows, err := tx.QueryContext(ctx, bindingColumns+` FROM resource_bindings
		WHERE workspace_id = ? AND provider = ? AND external_id = ? ORDER BY id`,
		b.WorkspaceID, b.Provider, b.ExternalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.ResourceBinding
	for rows.Next() {
		row, err := scanBinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func sameBindingRows(a, b []*domain.ResourceBinding) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].ConnectionID != b[i].ConnectionID {
			return false
		}
	}
	return true
}

// migrateBindingCursor moves pending sync state from the prior binding row to
// the successor, merging with any destination checkpoint so neither can hide
// pending work.
func migrateBindingCursor(ctx context.Context, tx *sql.Tx, sourceConnection, sourceBinding, destConnection, destBinding string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO binding_sync_cursors
		(connection_id, binding_id, cursor_ms, last_synced_at_ms, last_full_ms, last_error, comment_automation_since_ms)
		SELECT ?, ?, cursor_ms, last_synced_at_ms, last_full_ms, last_error, comment_automation_since_ms
		FROM binding_sync_cursors WHERE connection_id = ? AND binding_id = ?
		ON CONFLICT(connection_id, binding_id) DO UPDATE SET
			cursor_ms = CASE WHEN excluded.cursor_ms < binding_sync_cursors.cursor_ms THEN excluded.cursor_ms ELSE binding_sync_cursors.cursor_ms END,
			last_synced_at_ms = CASE WHEN excluded.last_synced_at_ms > binding_sync_cursors.last_synced_at_ms THEN excluded.last_synced_at_ms ELSE binding_sync_cursors.last_synced_at_ms END,
			last_full_ms = CASE WHEN binding_sync_cursors.last_full_ms = 0 THEN excluded.last_full_ms ELSE binding_sync_cursors.last_full_ms END,
			last_error = CASE WHEN excluded.last_error <> '' THEN excluded.last_error ELSE binding_sync_cursors.last_error END,
			comment_automation_since_ms = CASE
				WHEN excluded.comment_automation_since_ms = 0 THEN binding_sync_cursors.comment_automation_since_ms
				WHEN binding_sync_cursors.comment_automation_since_ms = 0 THEN excluded.comment_automation_since_ms
				WHEN excluded.comment_automation_since_ms < binding_sync_cursors.comment_automation_since_ms THEN excluded.comment_automation_since_ms
				ELSE binding_sync_cursors.comment_automation_since_ms END`,
		destConnection, destBinding, sourceConnection, sourceBinding)
	return err
}

// reconcileInferredAutomations moves inferred automations whose effective
// binding changed (a takeover or a newly added more-specific binding). It
// compares each automation's current binding with the binding that now covers
// its instance, so broad automations on an unchanged parent stay put.
func (s *Store) reconcileInferredAutomations(ctx context.Context, tx *sql.Tx, b *domain.ResourceBinding) error {
	type move struct{ id, connectionID, instance string }
	automations, err := listAutomationsExec(ctx, tx, b.WorkspaceID)
	if err != nil {
		return fmt.Errorf("takeover: list automations: %w", err)
	}
	var moves []move
	for _, automation := range automations {
		if automation.Schedule != "" || !automation.ConnectionInferred || automation.Provider != b.Provider || automation.Instance == "" {
			continue
		}
		target, err := effectiveInferredConnection(ctx, tx, b.WorkspaceID, b.Provider, automation.Instance)
		if err != nil {
			return fmt.Errorf("takeover: resolve binding for %s: %w", automation.ID, err)
		}
		if target == "" || target == automation.ConnectionID {
			continue
		}
		moves = append(moves, move{id: automation.ID, connectionID: automation.ConnectionID, instance: automation.Instance})
	}
	sort.Slice(moves, func(i, j int) bool { return moves[i].id < moves[j].id })
	for _, candidate := range moves {
		// Lock the automation row, then re-check its current configuration. A
		// concurrent explicit re-pin must not make a later takeover fail busy.
		if _, err := tx.ExecContext(ctx, `UPDATE automations SET connection_inferred = connection_inferred WHERE id = ?`, candidate.id); err != nil {
			return fmt.Errorf("takeover: lock automation %s: %w", candidate.id, err)
		}
		var current struct {
			connectionID, provider, instance, schedule string
			inferred                                   int
		}
		err := tx.QueryRowContext(ctx, `SELECT connection_id, provider, instance, schedule, connection_inferred
			FROM automations WHERE id = ?`, candidate.id).
			Scan(&current.connectionID, &current.provider, &current.instance, &current.schedule, &current.inferred)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return fmt.Errorf("takeover: read automation %s: %w", candidate.id, err)
		}
		if current.inferred != 1 || current.schedule != "" || current.provider != b.Provider ||
			current.instance != candidate.instance || current.connectionID != candidate.connectionID {
			continue
		}
		target, err := effectiveInferredConnection(ctx, tx, b.WorkspaceID, b.Provider, current.instance)
		if err != nil {
			return fmt.Errorf("takeover: resolve binding for %s: %w", candidate.id, err)
		}
		if target == "" || target == current.connectionID {
			continue
		}
		active, err := automationHasActiveWork(ctx, tx, candidate.id)
		if err != nil {
			return fmt.Errorf("takeover: check active work for %s: %w", candidate.id, err)
		}
		if active {
			return fmt.Errorf("%w: %s", ErrBindingTakeoverActive, candidate.id)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE automations SET connection_id = ?
			WHERE id = ? AND connection_id = ? AND provider = ? AND instance = ? AND schedule = '' AND connection_inferred = 1`,
			target, candidate.id, current.connectionID, b.Provider, current.instance); err != nil {
			return fmt.Errorf("move automation connection: %w", err)
		}
	}
	return nil
}

// automationHasActiveWork reports whether an automation has a non-terminal run
// or a running group execution.
func automationHasActiveWork(ctx context.Context, tx *sql.Tx, automationID string) (bool, error) {
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs
		WHERE automation_id = ? AND status NOT IN ('succeeded', 'failed', 'cancelled')`, automationID).Scan(&active); err != nil {
		return false, err
	}
	if active > 0 {
		return true, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT state_json FROM group_runs WHERE status = ?`, domain.GroupRunRunning)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return false, err
		}
		var state struct {
			AutomationID string `json:"automationId"`
		}
		if err := json.Unmarshal([]byte(raw), &state); err != nil {
			continue
		}
		if state.AutomationID == automationID {
			return true, nil
		}
	}
	return false, rows.Err()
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

// ListAllBindings returns every enabled binding across open workspaces.
func (s *Store) ListAllBindings(ctx context.Context) ([]*domain.ResourceBinding, error) {
	rows, err := s.db.QueryContext(ctx, bindingColumns+` FROM resource_bindings WHERE enabled = 1 AND `+openWorkspace+` ORDER BY created_at_ms ASC`)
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
