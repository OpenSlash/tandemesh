package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// maxTerminalStatus is how many records a terminal keeps; past it the least
// recently updated goes, as the spec asks.
const maxTerminalStatus = 64

// SetProgramStatus applies one OSC 7501 report to a terminal and returns the
// state its record had before ("" when it had none). A report replaces its
// record whole; clear removes the record and every record beneath it, or all
// of them without an id.
func (s *Store) SetProgramStatus(ctx context.Context, terminalID string, r domain.ProgramStatus) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("set program status: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	var prev string
	err = tx.QueryRowContext(ctx, `SELECT state FROM terminal_status WHERE terminal_id = ? AND record_id = ?`,
		terminalID, r.ID).Scan(&prev)
	if err != nil && err != sql.ErrNoRows {
		return "", fmt.Errorf("read program status: %w", err)
	}
	if r.State == domain.ProgramClear {
		q, args := `DELETE FROM terminal_status WHERE terminal_id = ?`, []any{terminalID}
		if r.ID != "" {
			q += ` AND (record_id = ? OR record_id LIKE ? ESCAPE '\')`
			args = append(args, r.ID, escapeLike(r.ID)+"/%")
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return "", fmt.Errorf("clear program status: %w", err)
		}
		return prev, tx.Commit()
	}
	updated := r.UpdatedAt
	if updated.IsZero() {
		updated = time.Now().UTC()
	}
	var progress any
	if r.Progress != nil {
		progress = *r.Progress
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO terminal_status
		(terminal_id, record_id, state, kind, progress, app, title, msg, updated_at_ms) VALUES (?,?,?,?,?,?,?,?,?)
		ON CONFLICT(terminal_id, record_id) DO UPDATE SET state = excluded.state, kind = excluded.kind,
			progress = excluded.progress, app = excluded.app, title = excluded.title, msg = excluded.msg,
			updated_at_ms = excluded.updated_at_ms`,
		terminalID, r.ID, r.State, r.Kind, progress, r.App, r.Title, r.Msg, ms(updated)); err != nil {
		return "", fmt.Errorf("write program status: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM terminal_status WHERE terminal_id = ? AND record_id NOT IN (
		SELECT record_id FROM terminal_status WHERE terminal_id = ? ORDER BY updated_at_ms DESC, record_id LIMIT ?)`,
		terminalID, terminalID, maxTerminalStatus); err != nil {
		return "", fmt.Errorf("trim program status: %w", err)
	}
	return prev, tx.Commit()
}

// ClearProgramStates removes a terminal's records in the given states:
// working and blocked when its program ends, done and error once seen.
// With no states it removes them all.
func (s *Store) ClearProgramStates(ctx context.Context, terminalID string, states ...string) error {
	q, args := `DELETE FROM terminal_status WHERE terminal_id = ?`, []any{terminalID}
	if len(states) > 0 {
		q += ` AND state IN (?` + strings.Repeat(",?", len(states)-1) + `)`
		for _, st := range states {
			args = append(args, st)
		}
	}
	if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("clear program states: %w", err)
	}
	return nil
}

// ProgramStatus returns the records of the given terminals, root records
// first. A record without an app takes its nearest ancestor's.
func (s *Store) ProgramStatus(ctx context.Context, terminalIDs ...string) (map[string][]domain.ProgramStatus, error) {
	out := map[string][]domain.ProgramStatus{}
	if len(terminalIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(terminalIDs))
	for i, id := range terminalIDs {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `SELECT terminal_id, record_id, state, kind, progress, app, title, msg, updated_at_ms
		FROM terminal_status WHERE terminal_id IN (?`+strings.Repeat(",?", len(terminalIDs)-1)+`)
		ORDER BY terminal_id, record_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list program status: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			terminalID string
			r          domain.ProgramStatus
			progress   sql.NullInt64
			updated    int64
		)
		if err := rows.Scan(&terminalID, &r.ID, &r.State, &r.Kind, &progress, &r.App, &r.Title, &r.Msg, &updated); err != nil {
			return nil, fmt.Errorf("scan program status: %w", err)
		}
		if progress.Valid {
			n := int(progress.Int64)
			r.Progress = &n
		}
		r.UpdatedAt = fromMS(updated)
		out[terminalID] = append(out[terminalID], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list program status: %w", err)
	}
	for _, records := range out {
		inheritApp(records)
	}
	return out, nil
}

// inheritApp fills in app from the nearest ancestor that has one.
func inheritApp(records []domain.ProgramStatus) {
	apps := map[string]string{}
	for _, r := range records {
		if r.App != "" {
			apps[r.ID] = r.App
		}
	}
	for i := range records {
		for id := records[i].ID; records[i].App == "" && id != ""; {
			cut := strings.LastIndex(id, "/")
			if cut < 0 {
				id = ""
			} else {
				id = id[:cut]
			}
			records[i].App = apps[id]
		}
	}
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
