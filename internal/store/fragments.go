package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// ListRunsWithFragments returns the runs that ended before the cutoff and
// have not had their streamed output merged since.
func (s *Store) ListRunsWithFragments(ctx context.Context, before time.Time) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM runs
		WHERE status IN (?, ?, ?) AND COALESCE(ended_at_ms, created_at_ms) < ?
			AND fragments_merged_at_ms <= COALESCE(ended_at_ms, created_at_ms)
		ORDER BY created_at_ms`, domain.RunSucceeded, domain.RunFailed, domain.RunCancelled, ms(before))
	if err != nil {
		return nil, fmt.Errorf("list runs with fragments: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan run with fragments: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// MergeRunFragments joins the pieces an ended run's agent streamed its output
// in, both in the run's events and in its session's transcript, and returns
// how many rows that saved. No text is lost: a reply is stored as thousands
// of rows of a few characters, which readers join anyway. A merged row keeps
// the place of its first piece, as readers do, so pages keep their borders.
func (s *Store) MergeRunFragments(ctx context.Context, runID string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("merge fragments: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	events, err := mergeEventFragments(ctx, tx, runID)
	if err != nil {
		return 0, fmt.Errorf("merge events of %s: %w", runID, err)
	}
	messages, err := mergeMessageFragments(ctx, tx, runID)
	if err != nil {
		return 0, fmt.Errorf("merge transcript of %s: %w", runID, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE runs SET fragments_merged_at_ms = ? WHERE id = ?`, ms(time.Now()), runID); err != nil {
		return 0, fmt.Errorf("mark %s merged: %w", runID, err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("merge fragments of %s: %w", runID, err)
	}
	return events + messages, nil
}

func mergeEventFragments(ctx context.Context, tx *sql.Tx, runID string) (int64, error) {
	type group struct {
		first, last int
		rest        map[string]any // the payload without its text
		text        strings.Builder
	}
	rows, err := tx.QueryContext(ctx, `SELECT seq, type, payload FROM run_events WHERE run_id = ? ORDER BY seq`, runID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var groups []*group
	var open *group
	for rows.Next() {
		var (
			seq      int
			typ, raw string
		)
		if err := rows.Scan(&seq, &typ, &raw); err != nil {
			return 0, err
		}
		rest, text, ok := eventFragment(typ, raw)
		if !ok {
			open = nil
			continue
		}
		if open == nil || !reflect.DeepEqual(open.rest, rest) {
			open = &group{first: seq, rest: rest}
			groups = append(groups, open)
		}
		open.last = seq
		open.text.WriteString(text)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	// The next event is numbered after the highest one, so the last row must
	// stay: a number given twice would be skipped by whoever follows the run.
	if open != nil {
		groups = groups[:len(groups)-1]
	}
	var removed int64
	for _, g := range groups {
		// Readers take a row that starts like this for the runner's own status
		// line and hide it, so a reply that happens to stays in pieces.
		if g.first == g.last || strings.HasPrefix(g.text.String(), "prompt finished:") {
			continue
		}
		payload := maps.Clone(g.rest)
		payload["text"] = g.text.String()
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE run_events SET payload = ? WHERE run_id = ? AND seq = ?`, string(raw), runID, g.first); err != nil {
			return 0, err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM run_events WHERE run_id = ? AND seq > ? AND seq <= ?`, runID, g.first, g.last)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		removed += n
	}
	return removed, nil
}

// eventFragment splits a streamed piece into its text and everything else.
func eventFragment(typ, raw string) (rest map[string]any, text string, ok bool) {
	if typ != "agent.message" {
		return nil, "", false
	}
	if err := json.Unmarshal([]byte(raw), &rest); err != nil {
		// Readers show nothing for such a row; it is left as it is.
		return nil, "", false
	}
	text, isText := rest["text"].(string)
	if chunk, _ := rest["chunk"].(bool); !chunk || !isText {
		return nil, "", false
	}
	delete(rest, "text")
	return rest, text, true
}

func mergeMessageFragments(ctx context.Context, tx *sql.Tx, runID string) (int64, error) {
	var sessionID string
	if err := tx.QueryRowContext(ctx, `SELECT session_id FROM runs WHERE id = ?`, runID).Scan(&sessionID); err != nil {
		return 0, err
	}
	if sessionID == "" {
		return 0, nil
	}
	type group struct {
		first, last string
		kind        string
		at          int64
		pieces      int
		text        strings.Builder
	}
	// The whole session is read, because a message of another run in between
	// separates two pieces.
	rows, err := tx.QueryContext(ctx, `SELECT id, run_id, role, kind, tool_call_id, created_at_ms, CASE WHEN run_id = ? THEN text ELSE '' END
		FROM session_messages WHERE session_id = ? ORDER BY id`, runID, sessionID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var groups []*group
	var open *group
	for rows.Next() {
		var (
			id, run, role, kind, call, text string
			at                              int64
		)
		if err := rows.Scan(&id, &run, &role, &kind, &call, &at, &text); err != nil {
			return 0, err
		}
		if run != runID || role != "assistant" || call != "" || (kind != "message.chunk" && kind != "thought") {
			open = nil
			continue
		}
		if open == nil || open.kind != kind {
			open = &group{first: id, kind: kind}
			groups = append(groups, open)
		}
		open.last, open.at = id, at
		open.pieces++
		open.text.WriteString(text)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var removed int64
	for _, g := range groups {
		if g.pieces == 1 {
			continue
		}
		// A transcript shows when a reply ended, so the last piece's time stays.
		if _, err := tx.ExecContext(ctx, `UPDATE session_messages SET text = ?, created_at_ms = ? WHERE id = ?`, g.text.String(), g.at, g.first); err != nil {
			return 0, err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM session_messages WHERE session_id = ? AND id > ? AND id <= ?`, sessionID, g.first, g.last)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		removed += n
	}
	return removed, nil
}
