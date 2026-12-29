package store

import (
	"context"
	"errors"
	"fmt"
)

// ErrRunNotActive is a run that has ended or not started; what came of it
// is settled.
var ErrRunNotActive = errors.New("run is not active")

// SetRunOutcome records what the agent says came of a run while it runs;
// the last report wins.
func (s *Store) SetRunOutcome(ctx context.Context, runID, outcome, reason string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE runs SET outcome = ?, outcome_reason = ?
		WHERE id = ? AND status IN ('leased', 'preparing', 'running', 'waiting_approval', 'finalizing')`,
		outcome, reason, runID)
	if err != nil {
		return fmt.Errorf("set run outcome: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("set run outcome: %w", err)
	} else if n == 0 {
		return ErrRunNotActive
	}
	return nil
}
