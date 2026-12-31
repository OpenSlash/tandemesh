package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// maxOutcomeReason bounds the reason an agent gives; it is a sentence.
const maxOutcomeReason = 500

type outcomeRequest struct {
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
}

// reportRunOutcome records what a task run's agent says came of the task.
// Only the run itself says it, with its own token, while it runs.
func (s *Server) reportRunOutcome(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	claims, ok := assistantClaims(r.Context())
	if !ok || claims.Scope != assistant.ScopeRun || claims.RunID != id {
		writeErr(w, http.StatusForbidden, "E_FORBIDDEN", "only the run reports its outcome")
		return
	}
	var req outcomeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if !domain.ValidRunOutcome(req.Outcome) {
		writeErr(w, http.StatusBadRequest, "E_OUTCOME", "outcome is done, skipped or handed_back")
		return
	}
	if req.Outcome != domain.RunOutcomeDone && req.Reason == "" {
		writeErr(w, http.StatusBadRequest, "E_REASON", "reason is required unless the outcome is done")
		return
	}
	req.Reason = truncate(req.Reason, maxOutcomeReason)
	if run, err := s.store.GetRun(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	} else if run == nil || !run.WorksOnTask() || s.groupMemberRun(r.Context(), run) {
		writeErr(w, http.StatusConflict, "E_STATE", "only a task run outside a group has an outcome")
		return
	}
	if err := s.store.SetRunOutcome(r.Context(), id, req.Outcome, req.Reason); err != nil {
		if errors.Is(err, store.ErrRunNotActive) {
			writeErr(w, http.StatusConflict, "E_STATE", "the run is not running")
			return
		}
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	// The run's outcome is what decides; the event only shows it in the
	// history, so a failure to add it is logged rather than undoing the report.
	if _, err := s.store.AppendEvent(r.Context(), id, domain.EventRunOutcome, map[string]any{"outcome": req.Outcome, "reason": req.Reason}); err != nil {
		s.log.Warn("record run outcome event", "run", id, "err", err)
	}
	writeJSON(w, http.StatusOK, req)
}
