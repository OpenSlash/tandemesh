package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// flowRequest is a flow as people save it.
type flowRequest struct {
	WorkspaceID string            `json:"workspaceId"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Steps       []domain.FlowStep `json:"steps"`
}

func (s *Server) listFlowTemplates(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": domain.FlowTemplates()})
}

func (s *Server) listFlows(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	scope, ok := s.scopeOf(w, r, workspaceID)
	if !ok {
		return
	}
	items := []*domain.Flow{}
	for _, id := range scope {
		flows, err := s.store.ListFlows(r.Context(), id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		items = append(items, flows...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// checkFlow reads and checks a flow people send. Every problem is returned,
// so the editor can show them all at once.
func checkFlow(w http.ResponseWriter, r *http.Request) (*flowRequest, bool) {
	var req flowRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return nil, false
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeErr(w, http.StatusBadRequest, "E_NAME", "name is required")
		return nil, false
	}
	flow := domain.Flow{Steps: req.Steps}
	if errs := flow.Validate(); len(errs) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": map[string]any{"code": "E_FLOW", "message": strings.Join(errs, "\n"), "errors": errs},
		})
		return nil, false
	}
	return &req, true
}

func (s *Server) createFlow(w http.ResponseWriter, r *http.Request) {
	req, ok := checkFlow(w, r)
	if !ok {
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, req.WorkspaceID) {
		return
	}
	flow := &domain.Flow{WorkspaceID: req.WorkspaceID, Name: req.Name, Description: strings.TrimSpace(req.Description), Steps: req.Steps}
	if err := s.store.CreateFlow(r.Context(), flow); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, flow)
}

// flowFor loads the flow in the URL and checks the caller may use it.
func (s *Server) flowFor(w http.ResponseWriter, r *http.Request) *domain.Flow {
	flow, err := s.store.GetFlow(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return nil
	}
	if flow == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "flow not found")
		return nil
	}
	if !s.requireWorkspace(w, r, flow.WorkspaceID) {
		return nil
	}
	return flow
}

func (s *Server) getFlow(w http.ResponseWriter, r *http.Request) {
	if flow := s.flowFor(w, r); flow != nil {
		writeJSON(w, http.StatusOK, flow)
	}
}

func (s *Server) updateFlow(w http.ResponseWriter, r *http.Request) {
	flow := s.flowFor(w, r)
	if flow == nil {
		return
	}
	req, ok := checkFlow(w, r)
	if !ok {
		return
	}
	flow.Name, flow.Description, flow.Steps = req.Name, strings.TrimSpace(req.Description), req.Steps
	if err := s.store.UpdateFlow(r.Context(), flow); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, flow)
}

func (s *Server) deleteFlow(w http.ResponseWriter, r *http.Request) {
	flow := s.flowFor(w, r)
	if flow == nil {
		return
	}
	if err := s.store.DeleteFlow(r.Context(), flow.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
