package api

import (
	"net/http"
	"strconv"
)

// usageSummary reports what the runs of one workspace, or of all of them,
// spent over the last days.
func (s *Server) usageSummary(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	scope, ok := s.scopeOf(w, r, workspaceID)
	if !ok {
		return
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 || days > 365 {
		days = 30
	}
	summary, err := s.store.UsageSummary(r.Context(), scope, days)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, summary)
}
