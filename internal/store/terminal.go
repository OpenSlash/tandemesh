package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

const terminalColumns = `id, workspace_id, agent_session_id, machine_id, shell, cwd, cols, rows, status, exit_code, created_at_ms, last_seen_ms, name, cli_json, starts`

// CreateTerminalSession stores a pending terminal session.
func (s *Store) CreateTerminalSession(ctx context.Context, t *domain.TerminalSession) error {
	if t.ID == "" {
		t.ID = "term_" + ulid.Make().String()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now().UTC()
	}
	if t.Cols == 0 {
		t.Cols = 120
	}
	if t.Rows == 0 {
		t.Rows = 30
	}
	if t.Status == "" {
		t.Status = "pending"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO terminal_sessions
		(id, workspace_id, agent_session_id, machine_id, shell, cwd, cols, rows, status, exit_code, created_at_ms, last_seen_ms, name)
		VALUES (?,?,?,?,?,?,?,?,?,NULL,?,NULL,?)`,
		t.ID, t.WorkspaceID, t.AgentSessionID, t.MachineID, t.Shell, t.Cwd, t.Cols, t.Rows, t.Status, ms(t.CreatedAt), t.Name)
	return err
}

// RenameTerminalSession sets the name a person gave a terminal; empty clears it.
func (s *Store) RenameTerminalSession(ctx context.Context, id, name string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE terminal_sessions SET name = ? WHERE id = ?`, name, id); err != nil {
		return fmt.Errorf("rename terminal: %w", err)
	}
	return nil
}

// GetTerminalSession returns one terminal session or nil.
func (s *Store) GetTerminalSession(ctx context.Context, id string) (*domain.TerminalSession, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+terminalColumns+` FROM terminal_sessions WHERE id = ?`, id)
	return scanTerminalSession(row)
}

// ListTerminalSessions returns the terminal sessions of the workspaces, open
// ones first so that ended ones never push them past the limit, then the newest.
func (s *Store) ListTerminalSessions(ctx context.Context, workspaces []string, limit int) ([]*domain.TerminalSession, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	args := []any{}
	query := `SELECT ` + terminalColumns + ` FROM terminal_sessions WHERE ` + inClause("workspace_id", workspaces, &args) + `
		ORDER BY CASE WHEN status IN ('pending', 'running') THEN 0 ELSE 1 END, created_at_ms DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.TerminalSession
	for rows.Next() {
		t, err := scanTerminalSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// PendingTerminalSessions returns terminals waiting for a daemon.
func (s *Store) PendingTerminalSessions(ctx context.Context, machineID string) ([]*domain.TerminalSession, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+terminalColumns+` FROM terminal_sessions
		WHERE status = 'pending' AND machine_id = ? ORDER BY created_at_ms LIMIT 20`, machineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.TerminalSession
	for rows.Next() {
		t, err := scanTerminalSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ExitMachineTerminals marks a machine's running terminals exited, except
// those in keep, and returns which, also when it fails halfway. A daemon that registers again has
// restarted: its shells died with it, unless its terminal host kept them.
func (s *Store) ExitMachineTerminals(ctx context.Context, machineID string, keep []string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM terminal_sessions WHERE machine_id = ? AND status = 'running'`, machineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var gone []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if !slices.Contains(keep, id) {
			gone = append(gone, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var ended []string
	for _, id := range gone {
		// One closed or reopened since is no longer the machine's to lose.
		ok, err := s.changeTerminal(ctx, `UPDATE terminal_sessions SET status = 'exited', exit_code = NULL, last_seen_ms = ?
			WHERE id = ? AND status = 'running'`, ms(time.Now().UTC()), id)
		if err != nil {
			return ended, fmt.Errorf("exit terminal: %w", err)
		}
		if ok {
			ended = append(ended, id)
		}
	}
	return ended, nil
}

func (s *Store) changeTerminal(ctx context.Context, query string, args ...any) (bool, error) {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RunningSessionTerminals returns the running terminals opened beside an
// agent session.
func (s *Store) RunningSessionTerminals(ctx context.Context, sessionID string) ([]*domain.TerminalSession, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+terminalColumns+` FROM terminal_sessions
		WHERE agent_session_id = ? AND status = 'running'`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.TerminalSession
	for rows.Next() {
		t, err := scanTerminalSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetTerminalStatus updates status and last seen time.
func (s *Store) SetTerminalStatus(ctx context.Context, id, status string, exitCode *int) error {
	var code any
	if exitCode != nil {
		code = *exitCode
	}
	_, err := s.db.ExecContext(ctx, `UPDATE terminal_sessions SET status = ?, exit_code = ?, last_seen_ms = ? WHERE id = ?`,
		status, code, ms(time.Now().UTC()), id)
	return err
}

// ReportTerminalStatus is SetTerminalStatus for what a machine says about one
// start of the terminal; false when it has been reopened since. A machine
// that does not know of starts gives none.
func (s *Store) ReportTerminalStatus(ctx context.Context, id string, start *int, status string, exitCode *int) (bool, error) {
	if start == nil {
		return true, s.SetTerminalStatus(ctx, id, status, exitCode)
	}
	var code any
	if exitCode != nil {
		code = *exitCode
	}
	return s.changeTerminal(ctx, `UPDATE terminal_sessions SET status = ?, exit_code = ?, last_seen_ms = ? WHERE id = ? AND starts = ?`,
		status, code, ms(time.Now().UTC()), id, *start)
}

// SetTerminalCLI records the agent CLI running in a terminal, or that none
// is; false when that start of the terminal does not run (any more). What
// ran when a terminal ended thus stays.
func (s *Store) SetTerminalCLI(ctx context.Context, id string, start *int, cli *domain.TerminalCLI) (bool, error) {
	raw := ""
	if cli != nil {
		b, err := json.Marshal(cli)
		if err != nil {
			return false, fmt.Errorf("set terminal cli: %w", err)
		}
		raw = string(b)
	}
	query, args := `UPDATE terminal_sessions SET cli_json = ? WHERE id = ? AND status = 'running'`, []any{raw, id}
	if start != nil {
		query, args = query+` AND starts = ?`, append(args, *start)
	}
	ok, err := s.changeTerminal(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("set terminal cli: %w", err)
	}
	return ok, nil
}

// ReopenTerminalSession has a machine start an ended terminal's shell again,
// below mark in its output, and returns the mark's place there; false when
// it has not ended. What its last program reported goes, and so does input
// that never reached it.
func (s *Store) ReopenTerminalSession(ctx context.Context, id, cwd string, cols, rows int, mark string) (int, bool, error) {
	fail := func(err error) (int, bool, error) { return 0, false, fmt.Errorf("reopen terminal: %w", err) }
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback() //nolint:errcheck // after a commit there is nothing to undo
	res, err := tx.ExecContext(ctx, `UPDATE terminal_sessions SET status = 'pending', exit_code = NULL, starts = starts + 1,
		cwd = ?, cols = ?, rows = ? WHERE id = ? AND status IN ('exited', 'closed')`, cwd, cols, rows, id)
	if err != nil {
		return fail(err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if err != nil {
			return fail(err)
		}
		return 0, false, nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM terminal_status WHERE terminal_id = ?`, id); err != nil {
		return fail(err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM terminal_inputs WHERE terminal_id = ? AND consumed = 0`, id); err != nil {
		return fail(err)
	}
	var seq int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq),0)+1 FROM terminal_events WHERE terminal_id = ?`, id).Scan(&seq); err != nil {
		return fail(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO terminal_events (id, terminal_id, seq, data, created_at_ms) VALUES (?,?,?,?,?)`,
		"tev_"+ulid.Make().String(), id, seq, mark, ms(time.Now().UTC())); err != nil {
		return fail(err)
	}
	if err := tx.Commit(); err != nil {
		return fail(err)
	}
	return seq, true, nil
}

// SetTerminalSize records the size the terminal's viewer wants; agentd
// picks it up with the next input poll.
func (s *Store) SetTerminalSize(ctx context.Context, id string, cols, rows int) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE terminal_sessions SET cols = ?, rows = ? WHERE id = ?`, cols, rows, id); err != nil {
		return fmt.Errorf("set terminal size: %w", err)
	}
	return nil
}

// AppendTerminalOutput stores one output chunk and returns its sequence.
func (s *Store) AppendTerminalOutput(ctx context.Context, terminalID, data string) (int, error) {
	seq, _, err := s.AppendTerminalOutputOnce(ctx, terminalID, data, "")
	return seq, err
}

// AppendTerminalOutputOnce scopes a retry receipt to this terminal. The
// existing event is the receipt: a lost acknowledgment needs no second log.
// Callers serialize output for the terminal, including the viewer broadcast.
func (s *Store) AppendTerminalOutputOnce(ctx context.Context, terminalID, data, receipt string) (int, bool, error) {
	var seq int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq),0)+1 FROM terminal_events WHERE terminal_id = ?`, terminalID).Scan(&seq); err != nil {
		return 0, false, err
	}
	id := "tev_" + ulid.Make().String()
	if receipt != "" {
		id = "tev_" + terminalID + "_" + receipt
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO terminal_events (id, terminal_id, seq, data, created_at_ms) VALUES (?,?,?,?,?) ON CONFLICT(id) DO NOTHING`,
		id, terminalID, seq, data, ms(time.Now().UTC()))
	if err != nil {
		return 0, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	if n == 0 {
		var existing string
		if err := s.db.QueryRowContext(ctx, `SELECT seq, data FROM terminal_events WHERE id = ? AND terminal_id = ?`, id, terminalID).Scan(&seq, &existing); err != nil {
			return 0, false, err
		}
		if existing != data {
			return 0, false, fmt.Errorf("terminal output receipt reused with different data")
		}
	}
	return seq, n != 0, nil
}

// TerminalOutputSince returns output chunks after a sequence.
func (s *Store) TerminalOutputSince(ctx context.Context, terminalID string, after int) ([]domain.TerminalEvent, error) {
	return s.TerminalOutputPage(ctx, terminalID, after, -1)
}

// TerminalOutputPage bounds the amount of history held for each reconnecting
// viewer. A negative limit preserves the unpaged HTTP output contract.
func (s *Store) TerminalOutputPage(ctx context.Context, terminalID string, after, limit int) ([]domain.TerminalEvent, error) {
	// PostgreSQL rejects a negative LIMIT, so the unpaged read has none.
	query, args := `SELECT seq, data, created_at_ms FROM terminal_events WHERE terminal_id = ? AND seq > ? ORDER BY seq`, []any{terminalID, after}
	if limit >= 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.TerminalEvent, 0)
	for rows.Next() {
		var ev domain.TerminalEvent
		var created int64
		if err := rows.Scan(&ev.Seq, &ev.Data, &created); err != nil {
			return nil, err
		}
		ev.TerminalID = terminalID
		ev.CreatedAt = fromMS(created)
		out = append(out, ev)
	}
	return out, rows.Err()
}

// AppendTerminalInput queues terminal keystrokes for the daemon.
func (s *Store) AppendTerminalInput(ctx context.Context, terminalID, data string) error {
	var seq int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq),0)+1 FROM terminal_inputs WHERE terminal_id = ?`, terminalID).Scan(&seq); err != nil {
		return err
	}
	id := "tin_" + ulid.Make().String()
	_, err := s.db.ExecContext(ctx, `INSERT INTO terminal_inputs (id, terminal_id, seq, data, consumed, created_at_ms) VALUES (?,?,?,?,0,?)`,
		id, terminalID, seq, data, ms(time.Now().UTC()))
	return err
}

// TakeTerminalInputs marks and returns pending input chunks.
func (s *Store) TakeTerminalInputs(ctx context.Context, terminalID string) ([]domain.TerminalInput, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, seq, data, created_at_ms FROM terminal_inputs
		WHERE terminal_id = ? AND consumed = 0 ORDER BY seq LIMIT 100`, terminalID)
	if err != nil {
		return nil, err
	}
	var out []domain.TerminalInput
	maxSeq := 0
	for rows.Next() {
		var in domain.TerminalInput
		var created int64
		if err := rows.Scan(&in.ID, &in.Seq, &in.Data, &created); err != nil {
			rows.Close()
			return nil, err
		}
		in.TerminalID = terminalID
		in.CreatedAt = fromMS(created)
		out = append(out, in)
		if in.Seq > maxSeq {
			maxSeq = in.Seq
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if maxSeq > 0 {
		_, err = s.db.ExecContext(ctx, `UPDATE terminal_inputs SET consumed = 1 WHERE terminal_id = ? AND consumed = 0 AND seq <= ?`, terminalID, maxSeq)
	}
	return out, err
}

func scanTerminalSession(sc interface{ Scan(...any) error }) (*domain.TerminalSession, error) {
	var (
		t        domain.TerminalSession
		exitCode sql.NullInt64
		created  int64
		lastSeen sql.NullInt64
		cli      string
	)
	if err := sc.Scan(&t.ID, &t.WorkspaceID, &t.AgentSessionID, &t.MachineID, &t.Shell, &t.Cwd, &t.Cols, &t.Rows, &t.Status, &exitCode, &created, &lastSeen, &t.Name, &cli, &t.Starts); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if exitCode.Valid {
		code := int(exitCode.Int64)
		t.ExitCode = &code
	}
	if cli != "" {
		if err := json.Unmarshal([]byte(cli), &t.CLI); err != nil {
			return nil, fmt.Errorf("read terminal cli: %w", err)
		}
	}
	t.CreatedAt = fromMS(created)
	if lastSeen.Valid {
		ts := fromMS(lastSeen.Int64)
		t.LastSeenAt = &ts
	}
	return &t, nil
}
