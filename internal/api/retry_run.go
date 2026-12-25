package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

// modelRetryDelays is how long a run waits before each retry after its
// agent's model failed. Agents already retry within seconds themselves, so
// these leave an outage or a rate limit time to pass.
var modelRetryDelays = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute}

// retryLater puts a run whose agent's model failed back in the queue for a
// later attempt, and reports whether it did. A person waits for a chat
// reply, so a chat run fails at once. Nobody is notified until the last
// attempt ended.
func (s *Server) retryLater(ctx context.Context, id, code string) bool {
	if !domain.MayPass(code) {
		return false
	}
	run, err := s.store.GetRun(ctx, id)
	if err != nil {
		s.log.Warn("load run to retry", "run", id, "err", err)
		return false
	}
	if run == nil || run.Role == "chat" || run.Retries >= len(modelRetryDelays) {
		return false
	}
	at := time.Now().UTC().Add(modelRetryDelays[run.Retries])
	ok, err := s.store.RetryRunAt(ctx, run, at, s.cfg.ResumeGrace)
	if err != nil {
		s.log.Warn("schedule retry", "run", id, "err", err)
	}
	if !ok {
		return false
	}
	s.log.Info("model failed; run is tried again later", "run", id, "retry", run.Retries+1, "at", at)
	_, _ = s.store.AppendEvent(ctx, id, domain.EventRunRetryScheduled, map[string]any{
		"retry": run.Retries + 1, "at": at.Format(time.RFC3339), "code": code,
	})
	return true
}

// retryRun clones a failed or cancelled run back into the queue. A run
// waiting to be tried again is tried now instead.
func (s *Server) retryRun(w http.ResponseWriter, r *http.Request) {
	orig, err := s.store.GetRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if orig == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "run not found")
		return
	}
	if orig.RetryAt != nil && orig.Status == domain.RunQueued {
		if !s.requireWorkspace(w, r, orig.WorkspaceID) {
			return
		}
		ok, err := s.store.RetryRunNow(r.Context(), orig.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		if !ok {
			writeErr(w, http.StatusConflict, "E_STATE", "the run is no longer waiting to be tried again")
			return
		}
		orig.RetryAt = nil
		writeJSON(w, http.StatusOK, orig)
		return
	}
	if orig.Status != domain.RunFailed && orig.Status != domain.RunCancelled {
		writeErr(w, http.StatusConflict, "E_STATE", "only failed or cancelled runs can be retried")
		return
	}
	if !s.requireWorkspace(w, r, orig.WorkspaceID) {
		return
	}
	id := "run_" + ulid.Make().String()
	clone := *orig
	clone.ID = id
	clone.Status = domain.RunQueued
	clone.MachineID = ""
	clone.Fence = 0
	clone.Attempt = 0
	clone.Retries = 0
	clone.RetryAt = nil
	clone.ErrorCode = ""
	clone.ErrorMessage = ""
	clone.CreatedAt = time.Now().UTC()
	clone.StartedAt = nil
	clone.EndedAt = nil
	clone.LeaseExpiresAt = nil
	clone.Branch = brand.BranchPrefix() + id[len(id)-8:]
	clone.VariantOf = orig.ID
	clone.VariantLabel = "retry"
	clone.CreatedBy = s.actingUser(r)
	if err := s.store.CreateRun(r.Context(), &clone); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	_, _ = s.store.AppendEvent(r.Context(), orig.ID, "run.retried", map[string]any{"newRunId": clone.ID})
	_, _ = s.store.AppendEvent(r.Context(), clone.ID, domain.EventRunCreated, map[string]any{
		"provider": clone.Work.Provider,
		"url":      clone.Work.URL,
		"retryOf":  orig.ID,
	})
	if orig.SessionID != "" {
		_, _ = s.store.AppendSessionMessage(r.Context(), &domain.SessionMessage{
			SessionID: orig.SessionID, RunID: clone.ID, Role: "system", Kind: "retry", Text: "Retried run",
		})
	}
	writeJSON(w, http.StatusCreated, &clone)
}
