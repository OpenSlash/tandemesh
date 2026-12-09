package api

import (
	"net/http"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// groupFlowView is a group's flow as the editor shows it: the flow in use,
// whether the group set it, and what is wrong with it for the members it
// has now (a member may have left since it was saved).
type groupFlowView struct {
	Flow   domain.GroupFlow `json:"flow"`
	Custom bool             `json:"custom"`
	Errors []string         `json:"errors"`
}

func (s *Server) groupFlowView(r *http.Request, group *domain.Group) *groupFlowView {
	t, err := s.loadTeam(r.Context(), group.ID)
	if err != nil {
		// A group without members still has a flow to show and edit.
		return &groupFlowView{Flow: domain.DefaultGroupFlow(0, false), Custom: group.Flow != nil, Errors: []string{err.Error()}}
	}
	view := &groupFlowView{Flow: domain.DefaultGroupFlow(len(t.members), t.reviewer != ""), Errors: []string{}}
	if group.Flow != nil {
		view.Flow, view.Custom = *group.Flow, true
		if errs := group.Flow.Validate(t.roles()); len(errs) > 0 {
			view.Errors = errs
		}
	}
	return view
}

func (s *Server) getGroupFlow(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	writeJSON(w, http.StatusOK, s.groupFlowView(r, group))
}

// putGroupFlow saves a group's own flow once it passes every check.
func (s *Server) putGroupFlow(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	var flow domain.GroupFlow
	if err := decodeJSON(w, r, &flow); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	flow.Normalize()
	members, err := s.store.ListGroupMembers(r.Context(), group.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	roles := make(map[string]string, len(members))
	for _, m := range members {
		roles[m.AgentID] = m.Role
	}
	if errs := flow.Validate(roles); len(errs) > 0 {
		writeFlowErrors(w, errs)
		return
	}
	if err := s.store.SetGroupFlow(r.Context(), group.ID, &flow); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	group.Flow = &flow
	writeJSON(w, http.StatusOK, s.groupFlowView(r, group))
}

// deleteGroupFlow puts the group back on the default flow.
func (s *Server) deleteGroupFlow(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	if err := s.store.SetGroupFlow(r.Context(), group.ID, nil); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	group.Flow = nil
	writeJSON(w, http.StatusOK, s.groupFlowView(r, group))
}

// writeFlowErrors reports every problem with a flow, not only the first.
func writeFlowErrors(w http.ResponseWriter, errs []string) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
		"error": map[string]any{"code": "E_FLOW", "message": strings.Join(errs, "\n"), "errors": errs},
	})
}
