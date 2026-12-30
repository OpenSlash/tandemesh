package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const settingRunRetentionDays = "run_retention_days"

// RunRetentionDays returns after how many days a run's details are deleted;
// 0 keeps them.
func (s *Store) RunRetentionDays(ctx context.Context) (int, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM plane_settings WHERE name = ?`, settingRunRetentionDays).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read run retention: %w", err)
	}
	days, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("read run retention: %w", err)
	}
	return days, nil
}

// SetRunRetentionDays stores after how many days a run's details are deleted.
func (s *Store) SetRunRetentionDays(ctx context.Context, days int) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO plane_settings (name, value) VALUES (?, ?)
		ON CONFLICT(name) DO UPDATE SET value = excluded.value`, settingRunRetentionDays, strconv.Itoa(days))
	if err != nil {
		return fmt.Errorf("save run retention: %w", err)
	}
	return nil
}

// runClearable holds for a run whose details may go: it ended before the
// cutoff, its session has been quiet since, nobody is asked anything about
// it, and it is not the latest result of a task that is still open.
const runClearable = `runs.details_cleared_at_ms = 0 AND runs.status IN ('succeeded', 'failed', 'cancelled')
	AND COALESCE(runs.ended_at_ms, runs.created_at_ms) < ?
	AND NOT EXISTS (SELECT 1 FROM agent_sessions s WHERE s.id = runs.session_id AND s.updated_at_ms >= ?)
	AND NOT (EXISTS (SELECT 1 FROM tasks t WHERE t.id = runs.task_id AND t.status NOT IN ('done', 'cancelled'))
		AND NOT EXISTS (SELECT 1 FROM runs n WHERE n.task_id = runs.task_id AND n.created_at_ms > runs.created_at_ms))
	AND ` + runAttention + ` = ''`

// CountClearableRuns counts the runs whose details a cutoff would delete.
func (s *Store) CountClearableRuns(ctx context.Context, before time.Time) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs WHERE `+runClearable, ms(before), ms(before)).Scan(&n); err != nil {
		return 0, fmt.Errorf("count clearable runs: %w", err)
	}
	return n, nil
}

// ListClearableRuns returns the runs whose details a cutoff would delete.
func (s *Store) ListClearableRuns(ctx context.Context, before time.Time) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT runs.id FROM runs WHERE `+runClearable+` ORDER BY runs.created_at_ms`, ms(before), ms(before))
	if err != nil {
		return nil, fmt.Errorf("list clearable runs: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan clearable run: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ClearRunDetails deletes what a run's agent did on the way: its messages,
// thoughts, plans, tool calls with their output, and the diff. The run, its
// milestones, its final reply, what people wrote and every approval stay. It
// reports false when the run no longer qualifies.
func (s *Store) ClearRunDetails(ctx context.Context, runID string, before time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("clear run details: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Checked again here: someone may have continued the session meanwhile.
	res, err := tx.ExecContext(ctx, `UPDATE runs SET details_cleared_at_ms = ? WHERE runs.id = ? AND `+runClearable,
		ms(time.Now()), runID, ms(before), ms(before))
	if err != nil {
		return false, fmt.Errorf("mark %s cleared: %w", runID, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	first, last, err := finalReplyEvents(ctx, tx, runID)
	if err != nil {
		return false, fmt.Errorf("find final reply of %s: %w", runID, err)
	}
	// The line that ends a turn stays: readers tell a model failure by it.
	if _, err := tx.ExecContext(ctx, `DELETE FROM run_events WHERE run_id = ? AND NOT (seq >= ? AND seq <= ?)
		AND type IN ('agent.message', 'agent.message.complete', 'agent.plan', 'tool.call', 'tool.result', 'workspace.diff')
		AND NOT (type = 'agent.message' AND payload LIKE '%"text":"prompt finished:%')`, runID, first, last); err != nil {
		return false, fmt.Errorf("delete events of %s: %w", runID, err)
	}
	if err := clearSessionDetails(ctx, tx, runID); err != nil {
		return false, fmt.Errorf("delete transcript of %s: %w", runID, err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("clear details of %s: %w", runID, err)
	}
	return true, nil
}

// finalReplyEvents returns the first and last number of the events that hold
// the run's last reply. A streamed reply may still be in pieces; one that was
// not streamed is the last whole message.
func finalReplyEvents(ctx context.Context, tx *sql.Tx, runID string) (first, last int, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT seq, type, payload FROM run_events WHERE run_id = ? ORDER BY seq`, runID)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	var (
		streamed, whole [2]int
		openID          string
		open            bool
	)
	for rows.Next() {
		var (
			seq      int
			typ, raw string
		)
		if err := rows.Scan(&seq, &typ, &raw); err != nil {
			return 0, 0, err
		}
		if rest, _, ok := eventFragment(typ, raw); ok {
			if role, _ := rest["role"].(string); role != "thought" {
				id, _ := rest["messageId"].(string)
				if !open || id != openID {
					streamed[0] = seq
				}
				streamed[1], openID, open = seq, id, true
				continue
			}
		}
		open = false
		if saysWhole(typ, raw) {
			whole = [2]int{seq, seq}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	if streamed[1] > 0 {
		return streamed[0], streamed[1], nil
	}
	return whole[0], whole[1], nil
}

// saysWhole tells whether an event holds a whole reply, not a piece of one,
// a thought or the runner's own status line.
func saysWhole(typ, raw string) bool {
	if typ != "agent.message" && typ != "agent.message.complete" {
		return false
	}
	var p struct {
		Text string `json:"text"`
		Role string `json:"role"`
	}
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return false // unreadable to every reader, so not a reply
	}
	return p.Role != "thought" && strings.TrimSpace(p.Text) != "" && !strings.HasPrefix(p.Text, "prompt finished:")
}

func clearSessionDetails(ctx context.Context, tx *sql.Tx, runID string) error {
	rows, err := tx.QueryContext(ctx, `SELECT m.id, m.kind FROM session_messages m JOIN runs r ON r.session_id = m.session_id
		WHERE r.id = ? AND m.run_id = r.id AND m.role = 'assistant' ORDER BY m.id`, runID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var first, last, lastKind string
	for rows.Next() {
		var id, kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return err
		}
		if kind == "message" || kind == "message.chunk" {
			if lastKind != kind {
				first = id
			}
			last = id
		}
		lastKind = kind
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM session_messages WHERE session_id = (SELECT session_id FROM runs WHERE id = ?) AND run_id = ?
		AND role <> 'user' AND kind IN ('message', 'message.chunk', 'thought', 'plan', 'tool', 'result') AND NOT (id >= ? AND id <= ?)`,
		runID, runID, first, last)
	return err
}

// StorageSize returns the size of the database and how much of it is free
// for reuse. compactable says whether Compact can give that space back.
func (s *Store) StorageSize(ctx context.Context) (size, free int64, compactable bool, err error) {
	if s.postgres {
		err = s.db.QueryRowContext(ctx, `SELECT pg_database_size(current_database())`).Scan(&size)
		if err != nil {
			err = fmt.Errorf("database size: %w", err)
		}
		return size, 0, false, err
	}
	var pages, freePages, pageSize int64
	for _, q := range []struct {
		pragma string
		into   *int64
	}{{"page_count", &pages}, {"freelist_count", &freePages}, {"page_size", &pageSize}} {
		if err := s.db.QueryRowContext(ctx, `PRAGMA `+q.pragma).Scan(q.into); err != nil {
			return 0, 0, false, fmt.Errorf("database size: %w", err)
		}
	}
	return pages * pageSize, freePages * pageSize, true, nil
}

// ErrNotCompactable is returned for a database that manages its own space.
var ErrNotCompactable = errors.New("this database reclaims space on its own")

// Compact rewrites the SQLite file without its free space. Everything else
// waits meanwhile, and the disk needs room for a second copy.
func (s *Store) Compact(ctx context.Context) error {
	if s.postgres {
		return ErrNotCompactable
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM`); err != nil {
		return fmt.Errorf("compact database: %w", err)
	}
	// The rewrite went through the write-ahead log, which would otherwise
	// stay as large as the database.
	if _, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return fmt.Errorf("compact database: %w", err)
	}
	return nil
}
