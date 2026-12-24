package store

import (
	"context"
	"fmt"
	"time"
)

// Retain only a tombstone after removal: a late client retry must not start
// another turn, even after the original input has left the visible queue.
type DirectInput struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	State string `json:"state"`
}

const activeInputs = `state NOT IN ('done', 'cancelled')`

func (s *Store) DirectQueue(ctx context.Context, conversation string) ([]DirectInput, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT message_id, body, state FROM direct_queue WHERE conversation_id=? AND `+activeInputs+` ORDER BY seq`, conversation)
	if err != nil {
		return nil, fmt.Errorf("read Direct queue: %w", err)
	}
	defer rows.Close()
	items := []DirectInput{}
	for rows.Next() {
		var item DirectInput
		if err := rows.Scan(&item.ID, &item.Text, &item.State); err != nil {
			return nil, fmt.Errorf("read Direct input: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Bound both the number of outstanding messages and the snapshot size.
func (s *Store) EnqueueDirect(ctx context.Context, conversation, id, text string) error {
	result, err := s.db.ExecContext(ctx, `INSERT INTO direct_queue(conversation_id,message_id,body,state,state_at_ms)
 SELECT ?,?,?,'queued',? WHERE (SELECT COUNT(*) FROM direct_queue WHERE conversation_id=? AND `+activeInputs+`) < 24
 ON CONFLICT(conversation_id,message_id) DO NOTHING`, conversation, id, text, time.Now().UnixMilli(), conversation)
	if err != nil {
		return fmt.Errorf("enqueue Direct input: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check Direct input: %w", err)
	}
	if n == 0 {
		var found int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM direct_queue WHERE conversation_id=? AND message_id=? AND (body=? OR body='')`, conversation, id, text).Scan(&found); err != nil {
			return fmt.Errorf("check Direct retry: %w", err)
		}
		if found == 0 {
			return fmt.Errorf("Direct queue full or id reused")
		}
	}
	return nil
}

// Compare-and-set makes cancellation and dispatch mutually exclusive. A
// disconnected writer may have reached the runtime, so never requeue it.
func (s *Store) MoveDirectInput(ctx context.Context, conversation, id, from, to string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE direct_queue SET state=?, state_at_ms=?, body=CASE WHEN ? IN ('cancelled','done') THEN '' ELSE body END WHERE conversation_id=? AND message_id=? AND state=?`, to, time.Now().UnixMilli(), to, conversation, id, from)
	if err != nil {
		return fmt.Errorf("transition Direct input: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count Direct transitions: %w", err)
	}
	if n != 1 {
		return fmt.Errorf("Direct input changed")
	}
	return nil
}

// DropDirectInputs cancels what waits, and gives up on what failed. What an
// agent works on stays, unless that agent is gone.
func (s *Store) DropDirectInputs(ctx context.Context, conversation string, agentGone bool) error {
	states := `state IN ('queued','uncertain','failed')`
	if agentGone {
		states = activeInputs
	}
	_, err := s.db.ExecContext(ctx, `UPDATE direct_queue SET state='cancelled', body='', state_at_ms=? WHERE conversation_id=? AND `+states, time.Now().UnixMilli(), conversation)
	if err != nil {
		return fmt.Errorf("drop Direct inputs: %w", err)
	}
	return nil
}

func (s *Store) RecoverDirectQueue(ctx context.Context, conversation string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE direct_queue SET state='uncertain', state_at_ms=? WHERE conversation_id=? AND state IN ('sending','running')`, time.Now().UnixMilli(), conversation)
	if err != nil {
		return fmt.Errorf("recover Direct input: %w", err)
	}
	return nil
}
