package api

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (s *Server) listAssignmentRules(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	items, err := s.store.ListAssignmentRules(r.Context(), workspaceID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// assignmentRuleRequest creates a rule, or changes the fields it carries.
type assignmentRuleRequest struct {
	WorkspaceID  string            `json:"workspaceId"`
	Name         *string           `json:"name"`
	Provider     *string           `json:"provider"`
	Instance     *string           `json:"instance"`
	Label        *string           `json:"label"`
	Author       *string           `json:"author"`
	Assignee     *string           `json:"assignee"`
	AgentID      *string           `json:"agentId"`
	GroupID      *string           `json:"groupId"`
	FlowID       *string           `json:"flowId"`
	Slots        map[string]string `json:"slots"`
	Repo         *string           `json:"repo"`
	AutoDispatch *bool             `json:"autoDispatch"`
	Policy       string            `json:"policy"`
	Enabled      *bool             `json:"enabled"`
	Priority     *int              `json:"priority"`
}

// saveAssignmentRule applies a request to a rule and answers with it.
func (s *Server) saveAssignmentRule(w http.ResponseWriter, r *http.Request, rule *domain.AssignmentRule, req assignmentRuleRequest, status int) {
	for _, f := range []struct{ field, value *string }{
		{&rule.Name, req.Name}, {&rule.Provider, req.Provider}, {&rule.Instance, req.Instance}, {&rule.Label, req.Label},
		{&rule.Author, req.Author}, {&rule.Assignee, req.Assignee}, {&rule.Repo, req.Repo},
		{&rule.AgentID, req.AgentID}, {&rule.GroupID, req.GroupID}, {&rule.FlowID, req.FlowID},
	} {
		if f.value != nil {
			*f.field = strings.TrimSpace(*f.value)
		}
	}
	if req.AutoDispatch != nil {
		rule.AutoDispatch = *req.AutoDispatch
		switch {
		case !rule.AutoDispatch:
			rule.Policy = "manual"
		case rule.Policy == "" || rule.Policy == "manual":
			rule.Policy = "conditional"
		}
	}
	if req.Policy != "" {
		rule.Policy = req.Policy
		rule.AutoDispatch = req.Policy != "manual"
	}
	if rule.Policy == "" {
		rule.Policy = "manual"
	}
	if req.Slots != nil {
		rule.Slots = req.Slots
	}
	if req.Enabled != nil {
		rule.Enabled = *req.Enabled
	}
	if req.Priority != nil {
		rule.Priority = *req.Priority
	}
	switch {
	case rule.GroupID != "":
		// A group works its own flow, or the shared one it chose.
		rule.AgentID, rule.FlowID, rule.Slots = "", "", nil
		group, err := s.store.GetGroup(r.Context(), rule.GroupID)
		if err != nil || group == nil || group.WorkspaceID != rule.WorkspaceID {
			writeErr(w, http.StatusBadRequest, "E_GROUP", "group not found in this workspace")
			return
		}
	case rule.AgentID != "":
		agent, err := s.store.GetAgent(r.Context(), rule.AgentID)
		if err != nil || agent == nil || !s.agentInWorkspace(agent, rule.WorkspaceID) {
			writeErr(w, http.StatusBadRequest, "E_AGENT", "agent not found in this workspace")
			return
		}
		if rule.FlowID == "" {
			rule.Slots = nil
			break
		}
		flow, err := s.flowByID(r.Context(), rule.WorkspaceID, rule.FlowID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "E_FLOW", err.Error())
			return
		}
		for slot, agentID := range rule.Slots {
			if agentID == "" || !slices.Contains(flow.Slots(), slot) {
				delete(rule.Slots, slot)
				continue
			}
			if agent, err := s.store.GetAgent(r.Context(), agentID); err != nil || agent == nil || !s.agentInWorkspace(agent, rule.WorkspaceID) {
				writeErr(w, http.StatusBadRequest, "E_AGENT", "agent "+agentID+" not found in this workspace")
				return
			}
		}
	default:
		writeErr(w, http.StatusBadRequest, "E_AGENT", "agentId or groupId is required")
		return
	}
	if err := s.store.UpsertAssignmentRule(r.Context(), rule); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, status, rule)
}

func (s *Server) createAssignmentRule(w http.ResponseWriter, r *http.Request) {
	var req assignmentRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, req.WorkspaceID) {
		return
	}
	rule := &domain.AssignmentRule{ID: "rule_" + ulid.Make().String(), WorkspaceID: req.WorkspaceID, Enabled: true}
	s.saveAssignmentRule(w, r, rule, req, http.StatusCreated)
}

// requestedRule is the rule a request names, or nil once it was refused.
func (s *Server) requestedRule(w http.ResponseWriter, r *http.Request) *domain.AssignmentRule {
	rule, err := s.store.GetAssignmentRule(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return nil
	}
	if rule == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "rule not found")
		return nil
	}
	if !s.requireWorkspace(w, r, rule.WorkspaceID) {
		return nil
	}
	return rule
}

func (s *Server) updateAssignmentRule(w http.ResponseWriter, r *http.Request) {
	var req assignmentRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if rule := s.requestedRule(w, r); rule != nil {
		s.saveAssignmentRule(w, r, rule, req, http.StatusOK)
	}
}

func (s *Server) deleteAssignmentRule(w http.ResponseWriter, r *http.Request) {
	rule := s.requestedRule(w, r)
	if rule == nil {
		return
	}
	if _, err := s.store.DeleteAssignmentRule(r.Context(), rule.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// applyAssignmentRules assigns a synced task and optionally dispatches it.
func (s *Server) applyAssignmentRules(ctx context.Context, task *domain.Task) *domain.Run {
	// Closed tasks (done or cancelled on the platform) are not routed or
	// dispatched; syncing an old closed issue must not start an agent.
	// Nor are pull requests: an agent's own would start the next agent.
	if task == nil || domain.TaskClosed(task.Status) || task.WorkType == domain.WorkPullRequest {
		return nil
	}
	rules, err := s.store.ListAssignmentRules(ctx, task.WorkspaceID)
	if err != nil {
		return nil
	}
	mappedAuthor, mappedAssignee := "", ""
	if item, err := s.store.ResolveExternalIdentity(ctx, task.WorkspaceID, task.Provider, task.Author); err == nil && item != nil {
		mappedAuthor = item.MemberID
	}
	if item, err := s.store.ResolveExternalIdentity(ctx, task.WorkspaceID, task.Provider, task.Assignee); err == nil && item != nil {
		mappedAssignee = item.MemberID
	}
	for _, rule := range rules {
		if !rule.Enabled || (rule.AgentID == "" && rule.GroupID == "") {
			continue
		}
		if rule.Policy != "always" && rule.Provider != "" && rule.Provider != task.Provider {
			continue
		}
		if rule.Policy != "always" && rule.Instance != "" && !domain.InstanceCovers(rule.Instance, task.Instance) {
			continue
		}
		if rule.Policy != "always" && rule.Label != "" && !containsFold(task.Labels, rule.Label) {
			continue
		}
		if rule.Policy != "always" && rule.Author != "" && !actorMatches(task.Author, mappedAuthor, rule.Author) {
			continue
		}
		if rule.Policy != "always" && rule.Assignee != "" && !actorMatches(task.Assignee, mappedAssignee, rule.Assignee) {
			continue
		}
		if rule.GroupID != "" {
			if err := s.store.SetTaskAssigneeGroup(ctx, task.ID, rule.GroupID); err != nil {
				return nil
			}
			task.AssigneeGroupID = rule.GroupID
			task.AssigneeAgentID = ""
			if !rule.AutoDispatch || task.AutoDispatchedAt != nil || task.ActiveRuns > 0 {
				return nil
			}
			gr, err := s.startGroupRun(ctx, task, rule.GroupID, rule.Repo)
			if err != nil {
				s.log.Warn("auto-dispatch to group", "task", task.ID, "group", rule.GroupID, "err", err)
				return nil
			}
			now := time.Now().UTC()
			_ = s.store.SetTaskAutoDispatched(ctx, task.ID, now)
			task.AutoDispatchedAt = &now
			return s.firstGroupRun(ctx, gr)
		}
		if err := s.store.SetTaskAssignee(ctx, task.ID, rule.AgentID); err != nil {
			return nil
		}
		task.AssigneeAgentID = rule.AgentID
		if !rule.AutoDispatch || task.AutoDispatchedAt != nil || task.ActiveRuns > 0 {
			return nil
		}
		if rule.FlowID != "" {
			return s.dispatchRuleFlow(ctx, task, rule)
		}
		prompt, err := s.taskPrompt(ctx, task, "")
		if err != nil {
			return nil
		}
		run, err := s.createTaskRun(ctx, task, rule.AgentID, "lead", rule.Repo, "", prompt)
		if err != nil {
			return nil
		}
		now := time.Now().UTC()
		_ = s.store.SetTaskAutoDispatched(ctx, task.ID, now)
		task.AutoDispatchedAt = &now
		return run
	}
	return nil
}

// dispatchRuleFlow has the rule's agent take the task through the rule's
// flow, and returns the flow's first run.
func (s *Server) dispatchRuleFlow(ctx context.Context, task *domain.Task, rule *domain.AssignmentRule) *domain.Run {
	flow, err := s.flowByID(ctx, task.WorkspaceID, rule.FlowID)
	if err != nil {
		s.log.Warn("auto-dispatch through a flow", "task", task.ID, "flow", rule.FlowID, "err", err)
		return nil
	}
	gr, err := s.startFlowRun(ctx, task, flow, rule.AgentID, rule.Slots, rule.Repo)
	if err != nil {
		s.log.Warn("auto-dispatch through a flow", "task", task.ID, "flow", rule.FlowID, "err", err)
		return nil
	}
	now := time.Now().UTC()
	_ = s.store.SetTaskAutoDispatched(ctx, task.ID, now)
	task.AutoDispatchedAt = &now
	return s.firstGroupRun(ctx, gr)
}

func actorMatches(external, mapped, expected string) bool {
	if strings.Contains(strings.ToLower(external), strings.ToLower(expected)) {
		return true
	}
	return mapped != "" && strings.EqualFold(mapped, expected)
}

func containsFold(items []string, needle string) bool {
	for _, item := range items {
		if strings.EqualFold(item, needle) {
			return true
		}
	}
	return false
}
