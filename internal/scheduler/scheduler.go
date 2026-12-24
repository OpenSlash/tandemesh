// Package scheduler matches queued runs to online machines, grants leases and
// re-queues runs whose lease expired.
package scheduler

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// Scheduler is a simple pull-based scheduler loop.
type Scheduler struct {
	store           *store.Store
	hub             *hub.Hub
	leaseTTL        time.Duration
	maxAttempts     int
	maxPerWorkspace int
	maxPerAgent     int
	resumeGrace     time.Duration
	assistant       AssistantAuth
	onRequeued      func(context.Context, []store.Requeued)
	log             *slog.Logger
}

// SetAssistantAuth sets how assistant runs get their plane token.
func (s *Scheduler) SetAssistantAuth(auth AssistantAuth) { s.assistant = auth }

// New creates a scheduler.
func New(st *store.Store, h *hub.Hub, leaseTTL time.Duration, maxAttempts int, log *slog.Logger) *Scheduler {
	if leaseTTL <= 0 {
		leaseTTL = 30 * time.Second
	}
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	return &Scheduler{store: st, hub: h, leaseTTL: leaseTTL, maxAttempts: maxAttempts, log: log}
}

// SetLimits configures optional active-run quotas. Zero means unlimited.
func (s *Scheduler) SetLimits(perWorkspace, perAgent int) {
	s.maxPerWorkspace = perWorkspace
	s.maxPerAgent = perAgent
}

// SetResumeGrace sets how long a run lost without notice waits for its
// machine. Zero keeps the store's default.
func (s *Scheduler) SetResumeGrace(d time.Duration) { s.resumeGrace = d }

// SetRequeueHook is told about every run the scheduler requeues or fails
// for losing its machine, so people can be told. Set it before Run.
func (s *Scheduler) SetRequeueHook(hook func(context.Context, []store.Requeued)) {
	s.onRequeued = hook
}

func (s *Scheduler) requeued(ctx context.Context, runs []store.Requeued) {
	if s.onRequeued != nil && len(runs) > 0 {
		s.onRequeued(ctx, runs)
	}
}

func (s *Scheduler) policy(now time.Time) store.RequeuePolicy {
	return store.RequeuePolicy{Now: now, MaxAttempts: s.maxAttempts, Grace: s.resumeGrace}
}

// Run blocks until ctx is cancelled, ticking every 500 ms.
func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Tick(ctx)
		}
	}
}

// Tick performs one scheduling pass. It is exported for tests.
func (s *Scheduler) Tick(ctx context.Context) {
	now := time.Now().UTC()
	s.expireApprovals(ctx, now)
	if err := s.store.ExpireAgentQuestions(ctx, now); err != nil {
		s.log.Warn("expire questions", "err", err)
	}
	s.markStaleMachines(ctx, now)

	expired, err := s.store.ExpireLeases(ctx, s.policy(now))
	if err != nil {
		s.log.Error("expire leases", "err", err)
	}
	RecordRequeued(ctx, s.store, s.log, expired, domain.EventRunLeaseExpired, "lease_expired")
	s.requeued(ctx, expired)

	queued, err := s.store.ListDueRuns(ctx, now, 100)
	if err != nil {
		s.log.Error("list queued", "err", err)
		return
	}
	if len(queued) == 0 {
		return
	}
	machines, err := s.store.ListMachines(ctx)
	if err != nil {
		s.log.Error("list machines", "err", err)
		return
	}

	active, err := s.store.ListActiveRuns(ctx)
	if err != nil {
		s.log.Error("list runs", "err", err)
		return
	}
	busy := map[string]int{}
	byWorkspace := map[string]int{}
	byAgent := map[string]int{}
	busySession := map[string]int{}
	for _, r := range active {
		switch r.Status {
		case domain.RunLeased, domain.RunPreparing, domain.RunRunning, domain.RunWaitingApproval:
			if r.MachineID != "" {
				busy[r.MachineID]++
			}
			byWorkspace[r.WorkspaceID]++
			if r.AgentID != "" {
				byAgent[r.AgentID]++
			}
			if r.SessionID != "" {
				busySession[r.SessionID]++
			}
		}
	}

	for _, run := range queued {
		if run.AffinityMachineID != "" && run.AffinityUntil != nil && now.After(*run.AffinityUntil) {
			// The machine did not come back in time: start fresh anywhere.
			if err := s.store.DropResume(ctx, run.ID); err != nil {
				s.log.Error("drop resume", "run", run.ID, "err", err)
				continue
			}
			_, _ = s.store.AppendEvent(ctx, run.ID, domain.EventRunResumeSkipped, map[string]any{
				"reason": "machine_unavailable", "machine": run.AffinityMachineID,
			})
			run.AffinityMachineID, run.BackendSessionID = "", ""
		}
		if s.maxPerWorkspace > 0 && byWorkspace[run.WorkspaceID] >= s.maxPerWorkspace {
			continue
		}
		if s.maxPerAgent > 0 && run.AgentID != "" && byAgent[run.AgentID] >= s.maxPerAgent {
			continue
		}
		if run.SessionID != "" && busySession[run.SessionID] > 0 {
			continue
		}
		machineID := ""
		backend := run.AgentID
		if agent, err := s.store.GetAgent(ctx, run.AgentID); err == nil && agent != nil {
			machineID = agent.MachineID
			if agent.Backend != "" {
				backend = agent.Backend
			}
		}
		if run.AffinityMachineID != "" {
			// Only that machine has the agent session and the worktree.
			machineID = run.AffinityMachineID
		}
		if guest := domain.GuestIDOf(run.CreatedBy); guest != "" {
			live, err := s.store.GuestLive(ctx, guest, now)
			if err != nil {
				s.log.Error("check guest", "run", run.ID, "err", err)
				continue
			}
			if !live {
				s.refuse(ctx, run, domain.CodeGuest, "the guest's access ended before the run started")
				continue
			}
		}
		isolation, err := IsolationFor(ctx, s.store, run)
		if err != nil {
			s.log.Error("read isolation", "run", run.ID, "err", err)
			continue
		}
		able := machines
		if isolation != nil {
			var reason string
			if able, reason = isolating(machines, backend, machineID, isolation.Guest); reason != "" {
				s.refuse(ctx, run, agent.CodeIsolation, reason)
				continue
			}
		}
		m := pickMachine(able, busy, backend, machineID)
		if m == nil {
			continue // no machine for this run; try the next one
		}
		fence, ok, err := s.store.AssignRun(ctx, run.ID, m.ID, now.Add(s.leaseTTL))
		if err != nil {
			s.log.Error("assign run", "run", run.ID, "err", err)
			continue
		}
		if !ok {
			continue // lost the race
		}
		busy[m.ID]++
		byWorkspace[run.WorkspaceID]++
		if run.AgentID != "" {
			byAgent[run.AgentID]++
		}
		if run.SessionID != "" {
			busySession[run.SessionID]++
		}
		_, _ = s.store.AppendEvent(ctx, run.ID, domain.EventRunLeased, map[string]any{
			"machine": m.ID,
			"fence":   fence,
		})
		s.log.Info("run leased", "run", run.ID, "machine", m.ID, "fence", fence)

		if s.hub != nil {
			tools := ToolsForRun(ctx, s.store, run, s.assistant, time.Now())
			sessionID := ""
			worktreePath := ""
			reasoning := ""
			if run.SessionID != "" {
				if sess, err := s.store.GetAgentSession(ctx, run.SessionID); err == nil && sess != nil {
					sessionID = sess.BackendSessionID
					reasoning = sess.Reasoning
					if sess.WorktreeID != "" {
						if wt, err := s.store.GetWorktree(ctx, sess.WorktreeID); err == nil && wt != nil {
							worktreePath = wt.Path
						}
					}
				}
			}
			dispatchID := ""
			if dispatch, err := s.store.ActiveDispatchByRun(ctx, run.ID); err == nil && dispatch != nil {
				dispatchID = dispatch.ID
				_ = s.store.StartDispatch(ctx, dispatch.ID)
			}
			resume := ResumeOf(ctx, s.store, run, m.ID)
			if resume.SessionID != "" {
				sessionID = resume.SessionID
			}
			branch := run.Branch
			if path, shared := GroupWorktree(ctx, s.store, run, m.ID); path != "" {
				worktreePath, branch = path, shared
			}
			payload, _ := json.Marshal(map[string]any{
				"resume":          resume.Resume,
				"resumeWorktree":  resume.Worktree,
				"attempt":         run.Attempt,
				"retries":         run.Retries,
				"repo":            run.Repo,
				"taskId":          run.TaskID,
				"dispatchId":      dispatchID,
				"sessionId":       sessionID,
				"sessionRecordId": run.SessionID,
				"worktreePath":    worktreePath,
				"base":            run.Base,
				"branch":          branch,
				"prompt":          PromptForRun(ctx, s.store, run),
				"agentId":         run.AgentID,
				"askTools":        tools.AskTools,
				"skillDocs":       tools.SkillDocs,
				"model":           tools.Model,
				"reasoning":       reasoning,
				"mcpServers":      tools.MCPServers,
				"isolation":       isolation,
			})
			s.hub.Send(m.ID, hub.Message{
				Type:    "lease.offer",
				RunID:   run.ID,
				Fence:   fence,
				Payload: payload,
			})
		}
	}
}

// expireApprovals fails approvals whose deadline passed and tells the machine.
func (s *Scheduler) expireApprovals(ctx context.Context, now time.Time) {
	items, err := s.store.ListExpiredApprovals(ctx, now)
	if err != nil {
		s.log.Error("list expired approvals", "err", err)
		return
	}
	for _, a := range items {
		ok, err := s.store.ExpireApproval(ctx, a.ID)
		if err != nil || !ok {
			continue
		}
		_, _ = s.store.AppendEvent(ctx, a.RunID, "approval.expired", map[string]any{
			"approvalId": a.ID,
			"tool":       a.Tool,
		})
		// A run whose machine is gone would wait for ever: take it back.
		if q, err := s.store.RequeueStranded(ctx, a.RunID, s.policy(now)); err != nil {
			s.log.Error("requeue stranded run", "run", a.RunID, "err", err)
		} else if q != nil {
			lost := []store.Requeued{*q}
			RecordRequeued(ctx, s.store, s.log, lost, domain.EventRunLeaseExpired, "approval_expired_machine_gone")
			s.requeued(ctx, lost)
			continue
		}
		run, err := s.store.GetRun(ctx, a.RunID)
		if err != nil || run == nil || run.MachineID == "" {
			continue
		}
		payload, _ := json.Marshal(map[string]string{"approvalId": a.ID, "decision": "expired"})
		s.hub.Send(run.MachineID, hub.Message{Type: "approval.decision", RunID: run.ID, Payload: payload})
		s.log.Warn("approval expired", "approval", a.ID, "run", a.RunID)
	}
}

// extractMCPServers reads the agent's MCP configuration: {"mcp":[{name,...}]}.
func extractMCPServers(tools map[string]any) []agent.MCPServer {
	if tools == nil {
		return nil
	}
	raw, ok := tools["mcp"]
	if !ok {
		return nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var out []agent.MCPServer
	if err := json.Unmarshal(data, &out); err != nil {
		return nil
	}
	return out
}

// extractAskTools reads the agent's approval policy: {"approval":{"ask":[...]}}.
func extractAskTools(tools map[string]any) []string {
	if tools == nil {
		return nil
	}
	raw, ok := tools["approval"].(map[string]any)
	if !ok {
		return nil
	}
	list, ok := raw["ask"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func pickMachine(machines []*domain.Machine, busy map[string]int, agentID, preferred string) *domain.Machine {
	var best *domain.Machine
	bestLoad := 0.0
	bestBusy := 0
	for _, m := range machines {
		if m.Status != "online" {
			continue
		}
		if preferred != "" && m.ID != preferred {
			continue
		}
		if time.Since(m.LastSeen) > 45*time.Second {
			continue
		}
		capacity := m.Concurrency
		if capacity <= 0 {
			capacity = 1
		}
		load := busy[m.ID]
		if load >= capacity {
			continue
		}
		if !machineSupports(m, agentID) {
			continue
		}
		ratio := float64(load) / float64(capacity)
		if best == nil || ratio < bestLoad || (ratio == bestLoad && load < bestBusy) {
			best = m
			bestLoad = ratio
			bestBusy = load
		}
	}
	return best
}

// markStaleMachines marks machines that stopped heartbeating as offline and
// re-queues their active runs so another healthy node can pick them up.
func (s *Scheduler) markStaleMachines(ctx context.Context, now time.Time) {
	cutoff := now.Add(-45 * time.Second)
	stale, err := s.store.ListStaleMachines(ctx, cutoff)
	if err != nil {
		s.log.Error("list stale machines", "err", err)
		return
	}
	for _, m := range stale {
		if err := s.store.SetMachineStatus(ctx, m.ID, "offline"); err != nil {
			s.log.Error("mark machine offline", "machine", m.ID, "err", err)
			continue
		}
		lost, err := s.store.RequeueRunsFromMachine(ctx, m.ID, s.policy(now))
		if err != nil {
			s.log.Error("requeue runs from stale machine", "machine", m.ID, "err", err)
		}
		RecordRequeued(ctx, s.store, s.log, lost, domain.EventRunLeaseExpired, "machine_offline")
		s.requeued(ctx, lost)
	}
}

func hasAgents(available []string, wanted string) bool {
	if wanted == "" || len(available) == 0 {
		return true
	}
	for _, a := range available {
		if a == wanted {
			return true
		}
	}
	return false
}

// machineSupports checks declared backends first, then detected runtimes.
func machineSupports(m *domain.Machine, wanted string) bool {
	if wanted == "" {
		return true
	}
	if hasAgents(m.Agents, wanted) && len(m.Agents) > 0 {
		return true
	}
	if _, ok := m.Runtimes[wanted]; ok {
		return true
	}
	return len(m.Agents) == 0 && len(m.Runtimes) == 0
}

// Resume says how a leased run continues an interrupted attempt.
type Resume struct {
	// Resume: this attempt continues an earlier one on the same machine.
	Resume bool
	// SessionID is the agent session to load, for runs outside a session
	// (session runs carry their session's own).
	SessionID string
	// Worktree is the earlier attempt's worktree, for runs outside a session.
	Worktree string
}

// ResumeOf decides whether a run leased to machineID continues its earlier
// attempt. Only the machine the run waited for has its agent session.
func ResumeOf(ctx context.Context, st *store.Store, run *domain.Run, machineID string) Resume {
	if run.Attempt == 0 || run.BackendSessionID == "" || run.AffinityMachineID != machineID {
		return Resume{}
	}
	out := Resume{Resume: true}
	if run.SessionID == "" {
		out.SessionID = run.BackendSessionID
		if wt, err := st.GetWorktreeByRun(ctx, run.ID); err == nil && wt != nil {
			out.Worktree = wt.Path
		}
	}
	return out
}

// GroupWorktree returns the worktree a group's members share for this run's
// task: the first member's, when it is on machineID. The group's own runs
// work in it, and so does a run that goes on in a member's session after the
// group ended, since it is asked to change what the group made. Any other run
// gets its own worktree.
func GroupWorktree(ctx context.Context, st *store.Store, run *domain.Run, machineID string) (path, branch string) {
	if run.Repo == "" || run.TaskID == "" {
		return "", ""
	}
	groups, err := st.ListGroupRuns(ctx, run.TaskID, "")
	if err != nil || len(groups) == 0 {
		return "", ""
	}
	if groups[0].Status != domain.GroupRunRunning && !continuesGroup(ctx, st, run, groups[0]) {
		return "", ""
	}
	first := groups[0].WorktreeRunID
	if first == "" || first == run.ID {
		return "", ""
	}
	owner, err := st.GetRun(ctx, first)
	if err != nil || owner == nil || owner.MachineID != machineID {
		return "", ""
	}
	wt, err := st.GetWorktreeByRun(ctx, first)
	if err != nil || wt == nil || wt.Path == "" || wt.ArchivedAt != nil {
		return "", ""
	}
	return wt.Path, wt.Branch
}

// continuesGroup reports whether run is in a session that worked on the task
// for the group.
func continuesGroup(ctx context.Context, st *store.Store, run *domain.Run, group *domain.GroupRun) bool {
	// A leased run carries the agent's own session id next to the record's.
	session := cmp.Or(run.SessionRecordID, run.SessionID)
	if session == "" {
		return false
	}
	runs, err := st.ListRunsByTask(ctx, run.TaskID)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(runs, func(r *domain.Run) bool {
		return r.ID != run.ID && r.SessionID == session &&
			!r.CreatedAt.Before(group.CreatedAt) && !r.CreatedAt.After(group.UpdatedAt)
	})
}

// RecordRequeued logs and records an event for each run that lost its
// machine. reason says how it was lost.
func RecordRequeued(ctx context.Context, st *store.Store, log *slog.Logger, runs []store.Requeued, event, reason string) {
	for _, q := range runs {
		log.Warn("run lost its machine", "run", q.Run.ID, "machine", q.Run.MachineID, "reason", reason,
			"attempt", q.Run.Attempt, "resumable", q.Resumable, "failed", q.Failed)
		_, _ = st.AppendEvent(ctx, q.Run.ID, event, map[string]any{
			"reason":    reason,
			"attempt":   q.Run.Attempt,
			"machine":   q.Run.MachineID,
			"resumable": q.Resumable,
			"failed":    q.Failed,
		})
	}
}
