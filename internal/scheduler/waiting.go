package scheduler

import (
	"context"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// WaitingFor says what keeps a queued run from starting, or nil when nothing
// does. For a run that is not queued it tells what a new one of its agent
// would wait for; machines that are only busy are left out then, as they may
// be free by the time it is sent.
func WaitingFor(ctx context.Context, st *store.Store, run *domain.Run) (*domain.RunWait, error) {
	queued := run.Status == domain.RunQueued
	if queued && run.RetryAt != nil && run.RetryAt.After(time.Now()) {
		return nil, nil // it says itself when it is tried again
	}
	backend, pinned := run.AgentID, ""
	if run.AgentID != "" {
		agent, err := st.GetAgent(ctx, run.AgentID)
		if err != nil {
			return nil, err
		}
		if agent != nil {
			pinned = agent.MachineID
			if agent.Backend != "" {
				backend = agent.Backend
			}
		}
	}
	if queued && run.AffinityMachineID != "" {
		pinned = run.AffinityMachineID
	}
	machines, err := st.ListMachines(ctx)
	if err != nil {
		return nil, err
	}
	idle := map[string]int{}
	if pickMachine(machines, idle, backend, pinned) == nil {
		out := &domain.RunWait{Reason: domain.WaitRuntime, Runtime: backend}
		for _, m := range machines {
			if m.ID != pinned {
				continue
			}
			out.Machine = m.Name
			if pickMachine([]*domain.Machine{m}, idle, "", "") == nil {
				out.Reason = domain.WaitOffline
			}
		}
		return out, nil
	}
	if !queued {
		return nil, nil
	}
	active, err := st.ListActiveRuns(ctx)
	if err != nil {
		return nil, err
	}
	busy := map[string]int{}
	for _, r := range active {
		if r.Status != domain.RunQueued && r.MachineID != "" {
			busy[r.MachineID]++
		}
	}
	if pickMachine(machines, busy, backend, pinned) != nil {
		return nil, nil
	}
	out := &domain.RunWait{Reason: domain.WaitBusy}
	for _, m := range machines {
		if m.ID == pinned {
			out.Machine = m.Name
		}
	}
	return out, nil
}
