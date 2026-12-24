package scheduler

import (
	"context"
	"fmt"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// IsolationFor returns what a run may use when its workspace isolates runs,
// or nil. The assistant is left out: it works through the plane's own tools,
// which are out of reach inside the walls.
func IsolationFor(ctx context.Context, st *store.Store, run *domain.Run) (*domain.Isolation, error) {
	ws, err := st.GetWorkspace(ctx, run.WorkspaceID)
	if err != nil || ws == nil || ws.Isolation == nil {
		return nil, err
	}
	if run.AgentID != "" {
		a, err := st.GetAgent(ctx, run.AgentID)
		if err != nil {
			return nil, err
		}
		if a != nil && a.Role == assistant.Role {
			return nil, nil
		}
	}
	return ws.Isolation, nil
}

// WhyNotIsolated says why a machine cannot run backend isolated, or "".
func WhyNotIsolated(m *domain.Machine, backend string) string {
	for _, st := range m.RuntimeDetails {
		switch {
		case st.ID != backend || st.CanIsolate == nil:
		case *st.CanIsolate:
			return ""
		case st.IsolationError != "":
			return st.IsolationError
		default:
			return "it did not say why"
		}
	}
	return "its version of agentd does not support isolation"
}

// isolating keeps the machines that can run backend isolated. A machine that
// does not say so may be too old to know the setting, and would run the
// agent without walls. reason is set when a machine that would do otherwise
// is online and none can, online or not: waiting would not help.
func isolating(machines []*domain.Machine, backend, preferred string) (able []*domain.Machine, reason string) {
	for _, m := range machines {
		if preferred != "" && m.ID != preferred || !machineSupports(m, backend) {
			continue
		}
		why := WhyNotIsolated(m, backend)
		if why == "" {
			able = append(able, m)
		}
		if why != "" && reason == "" && m.Status == "online" {
			reason = fmt.Sprintf("this workspace isolates its runs, and %s cannot: %s", m.Name, why)
		}
	}
	if len(able) > 0 {
		reason = ""
	}
	return able, reason
}

// refuse fails a queued run that no machine may start.
func (s *Scheduler) refuse(ctx context.Context, run *domain.Run, reason string) {
	ok, err := s.store.UpdateStatus(ctx, run.ID, domain.RunQueued, domain.RunFailed, agent.CodeIsolation, reason)
	if err != nil {
		s.log.Error("refuse run", "run", run.ID, "err", err)
		return
	}
	if !ok {
		return // cancelled meanwhile
	}
	_, _ = s.store.AppendEvent(ctx, run.ID, domain.EventRunFinished, map[string]any{
		"status": string(domain.RunFailed), "code": agent.CodeIsolation,
	})
	run.Status, run.ErrorCode, run.ErrorMessage = domain.RunFailed, agent.CodeIsolation, reason
	s.requeued(ctx, []store.Requeued{{Run: run, Failed: true}})
}
