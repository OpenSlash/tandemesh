package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// UpsertConnection stores a provider connection.
func (s *Store) UpsertConnection(ctx context.Context, c *domain.Connection) error {
	now := time.Now().UTC()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	if c.Status == "" {
		c.Status = domain.ConnectionPending
	}
	if c.AuthMethod == "" {
		c.AuthMethod = "access_token"
	}
	if c.SyncDirection == "" {
		c.SyncDirection = "read_write"
	}
	if c.ExecutionMode == "" {
		c.ExecutionMode = "cloud"
	}
	enabled := 0
	if c.Enabled {
		enabled = 1
	}
	var expires, callback any
	if c.TokenExpiresAt != nil {
		expires = ms(*c.TokenExpiresAt)
	}
	if c.LastCallbackAt != nil {
		callback = ms(*c.LastCallbackAt)
	}
	// Nil settings keep the stored ones: code that rebuilds a connection
	// from its parts must not wipe them.
	settings := ""
	if c.Settings != nil {
		raw, err := json.Marshal(c.Settings)
		if err != nil {
			return fmt.Errorf("connection settings: %w", err)
		}
		settings = string(raw)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO connections
		(id, provider, name, status, auth_method, sync_direction, instance, base_url, account_login,
		 execution_mode, runner_machine_id, token_expires_at_ms, last_callback_at_ms, enabled, created_at_ms, updated_at_ms, settings)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			provider = excluded.provider, name = excluded.name, status = excluded.status,
			auth_method = excluded.auth_method, sync_direction = excluded.sync_direction,
			instance = excluded.instance, base_url = excluded.base_url,
			account_login = excluded.account_login, execution_mode = excluded.execution_mode,
			runner_machine_id = excluded.runner_machine_id, token_expires_at_ms = excluded.token_expires_at_ms,
			last_callback_at_ms = excluded.last_callback_at_ms,
			enabled = excluded.enabled, updated_at_ms = excluded.updated_at_ms,
			settings = CASE WHEN excluded.settings = '' THEN connections.settings ELSE excluded.settings END`,
		c.ID, c.Provider, c.Name, c.Status, c.AuthMethod, c.SyncDirection, c.Instance, c.BaseURL,
		c.AccountLogin, c.ExecutionMode, c.RunnerMachineID, expires, callback, enabled, ms(c.CreatedAt), ms(c.UpdatedAt), settings)
	return err
}

// GetConnection returns one connection or nil.
func (s *Store) GetConnection(ctx context.Context, id string) (*domain.Connection, error) {
	row := s.db.QueryRowContext(ctx, connectionColumns+` FROM connections WHERE id = ?`, id)
	c, err := scanConnection(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return c, err
}

// ListConnections returns the connections of one provider.
func (s *Store) ListConnections(ctx context.Context, provider string) ([]*domain.Connection, error) {
	rows, err := s.db.QueryContext(ctx, connectionColumns+` FROM connections WHERE provider = ? ORDER BY created_at_ms ASC`, provider)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Connection
	for rows.Next() {
		c, err := scanConnection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListAllConnections returns every connection.
func (s *Store) ListAllConnections(ctx context.Context) ([]*domain.Connection, error) {
	rows, err := s.db.QueryContext(ctx, connectionColumns+` FROM connections ORDER BY created_at_ms ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Connection
	for rows.Next() {
		c, err := scanConnection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteConnection removes a connection row.
func (s *Store) DeleteConnection(ctx context.Context, id string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	for _, table := range connectionDependents {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE connection_id = ?`, id); err != nil {
			return false, fmt.Errorf("delete %s of connection: %w", table, err)
		}
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, tx.Commit()
}

// connectionDependents are the tables whose rows only make sense while their
// connection exists. Import batches are history and stay.
var connectionDependents = []string{
	"resource_bindings", "binding_sync_cursors", "sync_cursors",
	"connection_accounts", "automations", "outbox",
}

// pruneOrphanedConnectionRows removes rows left behind by connections that
// were deleted before DeleteConnection cascaded. An orphaned binding still
// claims its project, so binding it elsewhere fails with E_BOUND.
func (s *Store) pruneOrphanedConnectionRows(ctx context.Context) error {
	for _, table := range connectionDependents {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+
			` WHERE connection_id <> '' AND connection_id NOT IN (SELECT id FROM connections)`); err != nil {
			return fmt.Errorf("prune orphaned %s: %w", table, err)
		}
	}
	return nil
}

// SetConnectionStatus updates the connection lifecycle status.
func (s *Store) SetConnectionStatus(ctx context.Context, id, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE connections SET status = ?, updated_at_ms = ? WHERE id = ?`,
		status, ms(time.Now()), id)
	return err
}

const connectionColumns = `SELECT id, provider, name, status, auth_method, sync_direction, instance, base_url,
	account_login, execution_mode, runner_machine_id, token_expires_at_ms, last_callback_at_ms, enabled,
	created_at_ms, updated_at_ms, settings`

func scanConnection(sc interface{ Scan(...any) error }) (*domain.Connection, error) {
	var (
		c        domain.Connection
		expires  sql.NullInt64
		callback sql.NullInt64
		enabled  int
		created  int64
		updated  int64
		settings string
	)
	if err := sc.Scan(&c.ID, &c.Provider, &c.Name, &c.Status, &c.AuthMethod, &c.SyncDirection,
		&c.Instance, &c.BaseURL, &c.AccountLogin, &c.ExecutionMode, &c.RunnerMachineID,
		&expires, &callback, &enabled, &created, &updated, &settings); err != nil {
		return nil, err
	}
	if settings != "" {
		if err := json.Unmarshal([]byte(settings), &c.Settings); err != nil {
			return nil, fmt.Errorf("connection %s settings: %w", c.ID, err)
		}
	}
	c.TokenExpiresAt = fromNull(expires)
	c.LastCallbackAt = fromNull(callback)
	c.Enabled = enabled == 1
	c.CreatedAt = fromMS(created)
	c.UpdatedAt = fromMS(updated)
	return &c, nil
}
