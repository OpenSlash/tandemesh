package api

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/scheduler"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// resumeNever is the agent capability that opts an agent out of resume, for
// one that declares loadSession but does not keep its sessions.
const resumeNever = "resume:never"

func (s *Server) requeuePolicy() store.RequeuePolicy {
	return store.RequeuePolicy{Now: time.Now().UTC(), MaxAttempts: s.cfg.MaxAttempts, Grace: s.cfg.ResumeGrace}
}

// captureBackendSession keeps the agent's own session id on the run, so an
// interrupted attempt can continue it, and on the session for chat turns.
func (s *Server) captureBackendSession(ctx context.Context, runID string, payload map[string]any) {
	backendID, _ := payload["sessionId"].(string)
	if backendID == "" {
		return
	}
	run, err := s.store.GetRun(ctx, runID)
	if err != nil || run == nil {
		return
	}
	if run.SessionID != "" {
		if err := s.store.RecordSessionRun(ctx, run.SessionID, backendID, runID); err != nil {
			s.log.Warn("record backend session", "run", runID, "err", err)
		}
	}
	if a, err := s.store.GetAgent(ctx, run.AgentID); err == nil && a != nil && slices.Contains(a.Capabilities, resumeNever) {
		return
	}
	if err := s.store.SetRunBackendSession(ctx, runID, backendID); err != nil {
		s.log.Warn("record run backend session", "run", runID, "err", err)
	}
}

type interruptRequest struct {
	Fence  int64  `json:"fence"`
	Reason string `json:"reason"`
}

// interruptRun requeues a run its agentd is stopping on purpose (shutdown,
// upgrade, sleep). The run waits for that machine, which is expected back,
// and the machine takes no new work until it returns.
func (s *Server) interruptRun(w http.ResponseWriter, r *http.Request) {
	var req interruptRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Reason == "" {
		req.Reason = "agentd_stop"
	}
	q, err := s.store.InterruptRun(r.Context(), chi.URLParam(r, "id"), req.Fence, s.requeuePolicy())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if q == nil {
		writeErr(w, http.StatusConflict, "E_FENCE", "run is not held with this fence")
		return
	}
	if err := s.store.SetMachineStatus(r.Context(), q.Run.MachineID, "offline"); err != nil {
		s.log.Warn("mark stopping machine offline", "machine", q.Run.MachineID, "err", err)
	}
	scheduler.RecordRequeued(r.Context(), s.store, s.log, []store.Requeued{*q}, domain.EventRunInterrupted, req.Reason)
	s.AnnounceRequeued(r.Context(), []store.Requeued{*q})
	writeJSON(w, http.StatusOK, map[string]any{"resumable": q.Resumable, "failed": q.Failed})
}

// reconcileMachine requeues the runs a machine held before its agentd
// restarted: the new process runs none of them.
func (s *Server) reconcileMachine(ctx context.Context, machineID string) {
	runs, err := s.store.ReconcileMachine(ctx, machineID, s.requeuePolicy())
	if err != nil {
		s.log.Warn("reconcile machine runs", "machine", machineID, "err", err)
	}
	scheduler.RecordRequeued(ctx, s.store, s.log, runs, domain.EventRunInterrupted, "agentd_restarted")
	s.AnnounceRequeued(ctx, runs)
}
