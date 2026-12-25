package scheduler

import (
	"context"
	"fmt"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// IsolationFor returns what a run may use when its workspace isolates runs,
// or nil. A guest's has rules whatever the workspace says. The assistant is
// left out: it works through the plane's own tools, which are out of reach
// inside the walls.
func IsolationFor(ctx context.Context, st *store.Store, run *domain.Run) (*domain.Isolation, error) {
	ws, err := st.GetWorkspace(ctx, run.WorkspaceID)
	if err != nil {
		return nil, err
	}
	guest, err := guestIn(ctx, st, run)
	if err != nil {
		return nil, err
	}
	if guest != "" {
		return GuestIsolation(ctx, st, ws, guest)
	}
	if ws == nil || ws.Isolation == nil {
		return nil, nil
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

// GuestIsolation returns the rules for a guest's agents. They are open only
// when the owner chose so and the workspace does not isolate its own.
func GuestIsolation(ctx context.Context, st *store.Store, ws *domain.Workspace, guest string) (*domain.Isolation, error) {
	out := &domain.Isolation{Domains: []string{}, Guest: true}
	if ws != nil && ws.Isolation != nil {
		out.Domains = ws.Isolation.Domains
		return out, nil
	}
	var err error
	out.Open, err = st.GuestUnisolated(ctx, guest)
	return out, err
}

// guestIn returns the guest who had a say in a run, or "": they started it, or
// the conversation it goes on in, whoever goes on now.
func guestIn(ctx context.Context, st *store.Store, run *domain.Run) (string, error) {
	if guest := domain.GuestIDOf(run.CreatedBy); guest != "" {
		return guest, nil
	}
	// A leased run names its record apart from the agent's own session.
	id := run.SessionID
	if run.SessionRecordID != "" {
		id = run.SessionRecordID
	}
	if id == "" {
		return "", nil
	}
	sess, err := st.GetAgentSession(ctx, id)
	if err != nil || sess == nil {
		return "", err
	}
	return domain.GuestIDOf(sess.CreatedBy), nil
}

// WhyNotIsolated says why a machine cannot run backend isolated, for a guest
// or not, or "".
func WhyNotIsolated(m *domain.Machine, backend string, guest bool) string {
	for _, st := range m.RuntimeDetails {
		if st.ID != backend {
			continue
		}
		can, why := st.CanIsolate, st.IsolationError
		if guest && can != nil && *can {
			can, why = st.CanIsolateGuest, st.GuestError
		}
		switch {
		case can == nil:
		case *can:
			return ""
		case why != "":
			return why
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
func isolating(machines []*domain.Machine, backend, preferred string, guest bool) (able []*domain.Machine, reason string) {
	for _, m := range machines {
		if preferred != "" && m.ID != preferred || !machineSupports(m, backend) {
			continue
		}
		why := WhyNotIsolated(m, backend, guest)
		if why == "" {
			able = append(able, m)
		}
		if why != "" && reason == "" && m.Status == "online" {
			reason = fmt.Sprintf("this run must be isolated, and %s cannot: %s", m.Name, why)
		}
	}
	if len(able) > 0 {
		reason = ""
	}
	return able, reason
}

// refuse fails a queued run that no machine may start.
func (s *Scheduler) refuse(ctx context.Context, run *domain.Run, code, reason string) {
	ok, err := s.store.UpdateStatus(ctx, run.ID, domain.RunQueued, domain.RunFailed, code, reason)
	if err != nil {
		s.log.Error("refuse run", "run", run.ID, "err", err)
		return
	}
	if !ok {
		return // cancelled meanwhile
	}
	_, _ = s.store.AppendEvent(ctx, run.ID, domain.EventRunFinished, map[string]any{
		"status": string(domain.RunFailed), "code": code,
	})
	run.Status, run.ErrorCode, run.ErrorMessage = domain.RunFailed, code, reason
	s.requeued(ctx, []store.Requeued{{Run: run, Failed: true}})
}
