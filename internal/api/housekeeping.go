package api

import (
	"context"
	"time"
)

// webhookBodyKept is how long a delivery's payload stays for a replay.
const webhookBodyKept = 7 * 24 * time.Hour

// fragmentsKept is how long an ended run keeps its output in the pieces it was
// streamed in, so that a client that lost its connection midway can still
// continue from the piece it got last.
const fragmentsKept = 24 * time.Hour

// HousekeepingLoop keeps the database from growing with data nobody reads any
// more, at start and then hourly.
func (s *Server) HousekeepingLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		s.clearDeliveryBodies(ctx, time.Now())
		s.mergeFragments(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// clearDeliveryBodies drops old webhook payloads: copies of what the platform
// still has, and on a plane with busy webhooks the largest thing stored.
func (s *Server) clearDeliveryBodies(ctx context.Context, now time.Time) {
	cleared, err := s.store.ClearWebhookBodies(ctx, now.Add(-webhookBodyKept))
	if err != nil && ctx.Err() == nil {
		s.log.Warn("clear old webhook payloads", "error", err)
	}
	if cleared > 0 {
		s.log.Info("cleared old webhook payloads", "deliveries", cleared)
	}
}

// mergeFragments joins the streamed output of runs that ended a while ago.
// Each run is its own short write, so other work gets its turn in between.
func (s *Server) mergeFragments(ctx context.Context, now time.Time) {
	ids, err := s.store.ListRunsWithFragments(ctx, now.Add(-fragmentsKept))
	if err != nil {
		if ctx.Err() == nil {
			s.log.Warn("list runs with streamed fragments", "error", err)
		}
		return
	}
	var saved int64
	for _, id := range ids {
		n, err := s.store.MergeRunFragments(ctx, id)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.log.Warn("merge streamed fragments", "run", id, "error", err)
			continue
		}
		saved += n
	}
	if saved > 0 {
		s.log.Info("merged streamed fragments", "runs", len(ids), "rows", saved)
	}
}
