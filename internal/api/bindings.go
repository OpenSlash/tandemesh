package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

type bindingRequest struct {
	// WorkspaceID is where the resource is bound; connections are global.
	WorkspaceID string            `json:"workspaceId"`
	ExternalID  string            `json:"externalId"`
	Name        string            `json:"name"`
	Kind        string            `json:"kind"`
	Direction   string            `json:"direction"`
	AccountID   string            `json:"accountId"`
	Settings    map[string]string `json:"settings"`
	Enabled     *bool             `json:"enabled"`
	bindingAutomation
}

// bindingAutomation optionally lets an agent work the bound resource: when an
// agent is set, binding creates an automation in the workspace for new items.
type bindingAutomation struct {
	AgentID         string `json:"agentId,omitempty"`
	Comment         *bool  `json:"comment,omitempty"`
	Transition      string `json:"transition,omitempty"`
	CommentTemplate string `json:"commentTemplate,omitempty"`
}

// bindResource stores a binding and, when requested, its automation. The
// caller has checked workspace access and conflicts.
func (s *Server) bindResource(ctx context.Context, binding *domain.ResourceBinding, auto bindingAutomation) (*domain.Automation, error) {
	if err := s.store.UpsertBinding(ctx, binding); err != nil {
		return nil, err
	}
	if strings.TrimSpace(auto.AgentID) == "" {
		return nil, nil
	}
	comment := binding.Direction != "read"
	if auto.Comment != nil && binding.Direction != "read" {
		comment = *auto.Comment
	}
	automation := &domain.Automation{
		ID: "auto_" + ulid.Make().String(), WorkspaceID: binding.WorkspaceID,
		Name: binding.Name, Provider: binding.Provider, Instance: binding.ExternalID,
		AgentID: auto.AgentID, TriggerKind: domain.TriggerCreated, ConnectionID: binding.ConnectionID,
		Writeback: map[string]any{"comment": comment}, Enabled: true, Base: "main",
	}
	if auto.Transition != "" {
		automation.Writeback["transition"] = auto.Transition
	}
	if auto.CommentTemplate != "" {
		automation.Writeback["template"] = auto.CommentTemplate
	}
	if err := s.store.UpsertAutomation(ctx, automation); err != nil {
		return nil, err
	}
	return automation, nil
}

// unbindResource removes a binding with the automations made for it.
func (s *Server) unbindResource(ctx context.Context, binding *domain.ResourceBinding) error {
	if _, err := s.store.DeleteBinding(ctx, binding.ID); err != nil {
		return err
	}
	if automations, err := s.store.ListAutomations(ctx, binding.WorkspaceID); err == nil {
		for _, a := range automations {
			if a.ConnectionID == binding.ConnectionID && strings.EqualFold(a.Instance, binding.ExternalID) {
				_, _ = s.store.DeleteAutomation(ctx, a.ID)
			}
		}
	}
	s.pruneUnboundScope(ctx, binding.WorkspaceID, binding.Provider, binding.ExternalID)
	return nil
}

// taskConnectionID finds the connection a task's platform calls go through:
// the binding that brings its project into the task's workspace, else a
// connection scoped to that project.
func (s *Server) taskConnectionID(ctx context.Context, task *domain.Task) string {
	if bindings, err := s.store.ListBindings(ctx, task.WorkspaceID, ""); err == nil {
		for _, b := range bindings {
			if b.Enabled && b.Provider == task.Provider && domain.InstanceCovers(b.ExternalID, task.Instance) {
				return b.ConnectionID
			}
		}
	}
	if conns, err := s.store.ListConnections(ctx, task.Provider); err == nil {
		for _, c := range conns {
			if c.Instance != "" && domain.InstanceCovers(c.Instance, task.Instance) {
				return c.ID
			}
		}
	}
	return ""
}

// targetWorkspace is the workspace a request acts in: the body's, else the
// UI's current workspace header, else the default.
func targetWorkspace(r *http.Request, fromBody string) string {
	if fromBody != "" {
		return fromBody
	}
	if header := r.Header.Get("X-Tandemesh-Workspace"); header != "" {
		return header
	}
	return "ws_default"
}

func (s *Server) bindingKind(provider string) string {
	if ad, ok := s.integrations.Get(provider); ok {
		return ad.Manifest.ResourceKind()
	}
	return "resource"
}

func normalizeBindingDirection(value string) string {
	if value == "read" {
		return "read"
	}
	return "read_write"
}

func (s *Server) listConnectionBindings(w http.ResponseWriter, r *http.Request) {
	conn, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "connection not found")
		return
	}
	var items []*domain.ResourceBinding
	if workspaceID := r.URL.Query().Get("workspace"); workspaceID != "" {
		items, err = s.store.ListBindings(r.Context(), workspaceID, conn.ID)
	} else {
		items, err = s.store.ListConnectionBindings(r.Context(), conn.ID)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) createConnectionBinding(w http.ResponseWriter, r *http.Request) {
	conn, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "connection not found")
		return
	}
	var req bindingRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	req.ExternalID = strings.TrimSpace(req.ExternalID)
	if req.ExternalID == "" {
		writeErr(w, http.StatusBadRequest, "E_FIELDS", "externalId is required")
		return
	}
	workspaceID := targetWorkspace(r, req.WorkspaceID)
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	binding := &domain.ResourceBinding{
		ID: "bind_" + ulid.Make().String(), WorkspaceID: workspaceID,
		ConnectionID: conn.ID, Provider: conn.Provider, ExternalID: req.ExternalID,
		Name: req.Name, Kind: req.Kind, Direction: normalizeBindingDirection(req.Direction),
		AccountID: req.AccountID, Settings: req.Settings, Enabled: enabled,
	}
	if binding.Name == "" {
		binding.Name = binding.ExternalID
	}
	if binding.Kind == "" {
		binding.Kind = s.bindingKind(conn.Provider)
	}
	if s.rejectBoundElsewhere(w, r, binding.Provider, binding.ExternalID, binding.WorkspaceID) {
		return
	}
	automation, err := s.bindResource(r.Context(), binding, req.bindingAutomation)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	response := map[string]any{"binding": binding}
	if automation != nil {
		response["automation"] = automationView(automation)
	}
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) patchBinding(w http.ResponseWriter, r *http.Request) {
	binding, err := s.store.GetBinding(r.Context(), chi.URLParam(r, "id"))
	if err != nil || binding == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "binding not found")
		return
	}
	if !s.requireWorkspace(w, r, binding.WorkspaceID) {
		return
	}
	var req bindingRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Name != "" {
		binding.Name = req.Name
	}
	if req.Kind != "" {
		binding.Kind = req.Kind
	}
	if req.AccountID != "" {
		binding.AccountID = req.AccountID
	}
	if req.Direction != "" {
		binding.Direction = normalizeBindingDirection(req.Direction)
	}
	if req.Settings != nil {
		binding.Settings = req.Settings
	}
	if req.Enabled != nil {
		binding.Enabled = *req.Enabled
	}
	if err := s.store.UpsertBinding(r.Context(), binding); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"binding": binding})
}

func (s *Server) deleteBinding(w http.ResponseWriter, r *http.Request) {
	binding, err := s.store.GetBinding(r.Context(), chi.URLParam(r, "id"))
	if err != nil || binding == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "binding not found")
		return
	}
	if !s.requireWorkspace(w, r, binding.WorkspaceID) {
		return
	}
	if err := s.unbindResource(r.Context(), binding); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// rejectBoundElsewhere answers 409 when another workspace already binds this
// resource or one that overlaps it (a Plane workspace and one of its
// projects): one external project belongs to one workspace, or its tasks
// would be synced into two.
func (s *Server) rejectBoundElsewhere(w http.ResponseWriter, r *http.Request, provider, externalID, workspaceID string) bool {
	all, err := s.store.ListAllBindings(r.Context())
	if err != nil {
		return false
	}
	other := boundElsewhere(all, provider, externalID, workspaceID)
	if other == nil {
		return false
	}
	name := other.WorkspaceID
	if ws, err := s.store.GetWorkspace(r.Context(), other.WorkspaceID); err == nil && ws != nil {
		name = ws.Name
	}
	writeErr(w, http.StatusConflict, "E_BOUND", fmt.Sprintf("%s is already bound to workspace %s", other.ExternalID, name))
	return true
}

// boundElsewhere returns a binding in another workspace that covers or is
// covered by externalID.
func boundElsewhere(all []*domain.ResourceBinding, provider, externalID, workspaceID string) *domain.ResourceBinding {
	for _, other := range all {
		if other.Provider != provider || other.WorkspaceID == workspaceID {
			continue
		}
		if domain.InstanceCovers(other.ExternalID, externalID) || domain.InstanceCovers(externalID, other.ExternalID) {
			return other
		}
	}
	return nil
}

// pruneUnboundScope cleans up after scope stops being bound in a workspace:
// synced tasks under it that no remaining binding covers are removed, or
// kept as unbound when they have execution history.
func (s *Server) pruneUnboundScope(ctx context.Context, workspaceID, provider, scope string) {
	var remaining []string
	if all, err := s.store.ListAllBindings(ctx); err == nil {
		for _, b := range all {
			if b.WorkspaceID == workspaceID && b.Provider == provider {
				remaining = append(remaining, b.ExternalID)
			}
		}
	}
	tasks, err := s.store.ListSyncedTaskScopes(ctx, workspaceID, provider)
	if err != nil {
		s.log.Warn("prune unbound tasks", "workspace", workspaceID, "err", err)
		return
	}
	pruned := 0
	for id, instance := range tasks {
		if !domain.InstanceCovers(scope, instance) || coveredByAny(remaining, instance) {
			continue
		}
		if _, err := s.store.PruneUnboundTask(ctx, id); err != nil {
			s.log.Warn("prune unbound task", "task", id, "err", err)
			continue
		}
		pruned++
	}
	if pruned > 0 {
		s.log.Info("pruned unbound tasks", "workspace", workspaceID, "scope", scope, "tasks", pruned)
	}
}

func coveredByAny(scopes []string, instance string) bool {
	for _, scope := range scopes {
		if domain.InstanceCovers(scope, instance) {
			return true
		}
	}
	return false
}
