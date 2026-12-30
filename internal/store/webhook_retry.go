package store

import (
	"context"
	"fmt"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// MaxDeliveryAttempts is how often a failed delivery is retried.
const MaxDeliveryAttempts = 5

// clearBodiesBatch keeps each write short: SQLite has one connection, and
// everything else waits for it.
const clearBodiesBatch = 200

// ClearWebhookBodies empties the stored payload of deliveries received before
// the cutoff and returns how many it emptied. The row stays, because a
// connection's sync status reads its latest delivery. A failed delivery that
// will still be retried keeps its payload.
func (s *Store) ClearWebhookBodies(ctx context.Context, before time.Time) (int64, error) {
	var cleared int64
	for {
		res, err := s.db.ExecContext(ctx, `UPDATE webhook_deliveries SET body = '' WHERE id IN (
			SELECT id FROM webhook_deliveries
			WHERE created_at_ms < ? AND body <> '' AND NOT (status = 'error' AND attempts < ?)
			LIMIT ?)`, ms(before), MaxDeliveryAttempts, clearBodiesBatch)
		if err != nil {
			return cleared, fmt.Errorf("clear webhook bodies: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return cleared, fmt.Errorf("clear webhook bodies: %w", err)
		}
		cleared += n
		if n < clearBodiesBatch {
			return cleared, nil
		}
	}
}

// ListRetryDeliveries returns failed deliveries whose backoff has elapsed.
func (s *Store) ListRetryDeliveries(ctx context.Context, maxAttempts, limit int) ([]*domain.WebhookDelivery, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if maxAttempts <= 0 {
		maxAttempts = MaxDeliveryAttempts
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, provider, automation_id, delivery, kind, status, reason, run_id, body, attempts, created_at_ms
		FROM webhook_deliveries WHERE status = 'error' AND attempts < ? AND retry_after_ms <= ? ORDER BY created_at_ms ASC LIMIT ?`,
		maxAttempts, ms(time.Now()), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.WebhookDelivery
	for rows.Next() {
		var (
			d       domain.WebhookDelivery
			created int64
		)
		if err := rows.Scan(&d.ID, &d.Provider, &d.AutomationID, &d.Delivery, &d.Kind, &d.Status, &d.Reason, &d.RunID, &d.Body, &d.Attempts, &created); err != nil {
			return nil, err
		}
		d.CreatedAt = fromMS(created)
		out = append(out, &d)
	}
	return out, rows.Err()
}

// MarkWebhookDeliveryStatus updates only the status column.
func (s *Store) MarkWebhookDeliveryStatus(ctx context.Context, id, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE webhook_deliveries SET status = ? WHERE id = ?`, status, id)
	return err
}

// BumpDeliveryRetry records a failed attempt and schedules exponential backoff.
func (s *Store) BumpDeliveryRetry(ctx context.Context, id string) error {
	attempts := 0
	_ = s.db.QueryRowContext(ctx, `SELECT attempts FROM webhook_deliveries WHERE id = ?`, id).Scan(&attempts)
	next := attempts + 1
	delay := time.Duration(1<<uint(next)) * time.Minute
	if delay > time.Hour {
		delay = time.Hour
	}
	_, err := s.db.ExecContext(ctx, `UPDATE webhook_deliveries SET attempts = ?, retry_after_ms = ? WHERE id = ?`,
		next, ms(time.Now().Add(delay)), id)
	return err
}
