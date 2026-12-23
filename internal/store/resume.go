package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// RequeuePolicy says how a run that lost its machine goes back to the queue.
type RequeuePolicy struct {
	Now         time.Time
	MaxAttempts int
	// Grace is how long a run lost without notice waits for its machine
	// before it starts fresh elsewhere.
	Grace time.Duration
}

// Requeued is one run that lost its machine.
type Requeued struct {
	Run *domain.Run
	// Failed: the run used up its attempts and is now failed.
	Failed bool
	// Resumable: the run waits for its machine to continue its session.
	Resumable bool
}

const defaultGrace = 10 * time.Minute

const activeStatuses = `'leased','preparing','running','waiting_approval'`

// ExpireLeases requeues runs whose lease expired, or fails them after the
// maximum number of attempts. A run waiting for approval holds no lease.
func (s *Store) ExpireLeases(ctx context.Context, p RequeuePolicy) ([]Requeued, error) {
	runs, err := s.selectRuns(ctx, `status IN ('leased','preparing','running')
		AND lease_expires_ms IS NOT NULL AND lease_expires_ms < ?`, ms(p.Now))
	if err != nil {
		return nil, err
	}
	return s.requeueAll(ctx, runs, false, p, "lease expired too many times")
}

// RequeueRunsFromMachine requeues the active runs of a machine that stopped
// heartbeating. Runs waiting for approval stay: their approval is decided
// when the machine returns, or expires as usual.
func (s *Store) RequeueRunsFromMachine(ctx context.Context, machineID string, p RequeuePolicy) ([]Requeued, error) {
	runs, err := s.selectRuns(ctx, `machine_id = ? AND status IN ('leased','preparing','running')`, machineID)
	if err != nil {
		return nil, err
	}
	return s.requeueAll(ctx, runs, false, p, "machine lost too many times")
}

// ReconcileMachine requeues every active run of a machine whose agentd just
// started: the new process holds none of them. They wait for this machine,
// which is back, so a resumable run continues here.
func (s *Store) ReconcileMachine(ctx context.Context, machineID string, p RequeuePolicy) ([]Requeued, error) {
	runs, err := s.selectRuns(ctx, `machine_id = ? AND status IN (`+activeStatuses+`)`, machineID)
	if err != nil {
		return nil, err
	}
	return s.requeueAll(ctx, runs, true, p, "interrupted too many times")
}

// RequeueStranded requeues a run still waiting for approval on a machine
// that is not online, once its approval expired: no agentd is left to act
// on the expiry, so the run would otherwise wait for ever.
func (s *Store) RequeueStranded(ctx context.Context, id string, p RequeuePolicy) (*Requeued, error) {
	runs, err := s.selectRuns(ctx, `id = ? AND status = 'waiting_approval'
		AND machine_id NOT IN (SELECT id FROM machines WHERE status = 'online')`, id)
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	out, err := s.requeueAll(ctx, runs, false, p, "machine lost too many times")
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return &out[0], nil
}

// InterruptRun requeues a run whose agentd stopped it on purpose. The fence
// proves the caller still holds the run. It returns nil when it does not.
func (s *Store) InterruptRun(ctx context.Context, id string, fence int64, p RequeuePolicy) (*Requeued, error) {
	runs, err := s.selectRuns(ctx, `id = ? AND fence = ? AND status IN (`+activeStatuses+`)`, id, fence)
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	out, err := s.requeueAll(ctx, runs, true, p, "interrupted too many times")
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return &out[0], nil
}

// DropResume gives up waiting for a run's machine: the next attempt starts
// a fresh session on any machine.
func (s *Store) DropResume(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE runs SET affinity_machine_id = '', affinity_until_ms = 0, backend_session_id = ''
		WHERE id = ? AND status = 'queued'`, id)
	return err
}

// SetRunBackendSession records the agent's own session for a run.
func (s *Store) SetRunBackendSession(ctx context.Context, id, sessionID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE runs SET backend_session_id = ? WHERE id = ?`, sessionID, id)
	return err
}

func (s *Store) selectRuns(ctx context.Context, where string, args ...any) ([]*domain.Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM runs WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// requeueAll puts runs back in the queue. Every requeue counts an attempt,
// so a run that keeps crashing its machine cannot loop for ever. A run with
// an agent session waits for its machine: until it returns when the stop
// was planned, for the grace period when it was not.
func (s *Store) requeueAll(ctx context.Context, runs []*domain.Run, planned bool, p RequeuePolicy, exhausted string) ([]Requeued, error) {
	if p.MaxAttempts <= 0 {
		p.MaxAttempts = 3
	}
	if p.Grace <= 0 {
		p.Grace = defaultGrace
	}
	if p.Now.IsZero() {
		p.Now = time.Now().UTC()
	}
	var out []Requeued
	for _, r := range runs {
		res, err := s.requeue(ctx, r, planned, p, exhausted)
		if err != nil {
			return out, fmt.Errorf("requeue %s: %w", r.ID, err)
		}
		if res != nil {
			out = append(out, *res)
		}
	}
	return out, nil
}

func (s *Store) requeue(ctx context.Context, r *domain.Run, planned bool, p RequeuePolicy, exhausted string) (*Requeued, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res := &Requeued{Run: r}
	var result sql.Result
	// Retries after a model failure have a limit of their own.
	if r.Attempt-r.Retries+1 >= p.MaxAttempts {
		res.Failed = true
		result, err = tx.ExecContext(ctx, `UPDATE runs SET status = ?, error_code = ?, error_message = ?, ended_at_ms = ?
			WHERE id = ? AND status = ? AND fence = ?`,
			string(domain.RunFailed), "E_ATTEMPTS", exhausted, ms(p.Now), r.ID, string(r.Status), r.Fence)
	} else {
		affinity, until := "", int64(0)
		if r.BackendSessionID != "" && r.MachineID != "" {
			res.Resumable = true
			affinity = r.MachineID
			if !planned {
				until = ms(p.Now.Add(p.Grace))
			}
		}
		result, err = tx.ExecContext(ctx, `UPDATE runs SET status = ?, machine_id = '', attempt = ?, lease_expires_ms = NULL,
			affinity_machine_id = ?, affinity_until_ms = ?
			WHERE id = ? AND status = ? AND fence = ?`,
			string(domain.RunQueued), r.Attempt+1, affinity, until, r.ID, string(r.Status), r.Fence)
	}
	if err != nil {
		return nil, err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return nil, nil // the run moved on meanwhile
	}
	// The agent that asked is gone; a resumed attempt asks again.
	if _, err := tx.ExecContext(ctx, `UPDATE approvals SET status = ?, decided_at_ms = ? WHERE run_id = ? AND status = ?`,
		domain.ApprovalExpired, ms(p.Now), r.ID, domain.ApprovalPending); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_questions SET status = 'expired' WHERE run_id = ? AND status = 'pending'`, r.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return res, nil
}

// RetryRunAt puts a run whose agent's model failed back in the queue until
// at. A run with an agent session waits for its machine for the grace period
// after that, then starts fresh elsewhere. It reports false when the caller
// no longer holds the run.
func (s *Store) RetryRunAt(ctx context.Context, r *domain.Run, at time.Time, grace time.Duration) (bool, error) {
	if grace <= 0 {
		grace = defaultGrace
	}
	affinity, until := "", int64(0)
	if r.BackendSessionID != "" && r.MachineID != "" {
		affinity, until = r.MachineID, ms(at.Add(grace))
	}
	res, err := s.db.ExecContext(ctx, `UPDATE runs SET status = ?, machine_id = '', attempt = attempt + 1, retries = retries + 1,
		retry_at_ms = ?, lease_expires_ms = NULL, affinity_machine_id = ?, affinity_until_ms = ?
		WHERE id = ? AND status = ? AND fence = ?`,
		string(domain.RunQueued), ms(at), affinity, until, r.ID, string(domain.RunRunning), r.Fence)
	if err != nil {
		return false, fmt.Errorf("retry run %s: %w", r.ID, err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ListDueRuns returns the queued runs that may start now, most urgent first.
// Runs waiting to be tried again are left out here, so that many of them
// cannot hide the ones behind them.
func (s *Store) ListDueRuns(ctx context.Context, now time.Time, limit int) ([]*domain.Run, error) {
	return s.selectRuns(ctx, `status = ? AND retry_at_ms <= ? ORDER BY priority DESC, created_at_ms ASC LIMIT ?`,
		string(domain.RunQueued), ms(now), limit)
}

// RetryRunNow ends a queued run's wait. It reports false when the run was
// not waiting.
func (s *Store) RetryRunNow(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE runs SET retry_at_ms = 0 WHERE id = ? AND status = ? AND retry_at_ms > 0`,
		id, string(domain.RunQueued))
	if err != nil {
		return false, fmt.Errorf("retry run %s now: %w", id, err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// PinRun makes a queued run wait for machineID, with no deadline: a group
// member whose agent may run anywhere works where the group's worktree is.
func (s *Store) PinRun(ctx context.Context, id, machineID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE runs SET affinity_machine_id = ?, affinity_until_ms = 0
		WHERE id = ? AND status = 'queued'`, machineID, id)
	return err
}
