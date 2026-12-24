package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/sandbox"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func (s *Server) listWorkspaces(w http.ResponseWriter, r *http.Request) {
	list := s.store.ListWorkspaces
	// Stopped workspaces are listed only when asked for, to restore or delete.
	if r.URL.Query().Get("disabled") == "1" {
		list = s.store.ListDisabledWorkspaces
	}
	items, err := list(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	visible := make([]*domain.Workspace, 0, len(items))
	for _, item := range items {
		if s.allowWorkspace(r.Context(), item.ID) {
			visible = append(visible, item)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": visible})
}

type workspaceRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
	// Workdir is optional on update; nil leaves it unchanged, "" clears it.
	Workdir *string `json:"workdir"`
	// Instructions is optional on update; nil leaves them unchanged.
	Instructions *string `json:"instructions"`
	// Isolation is optional on update; nil leaves it unchanged.
	Isolation *isolationRequest `json:"isolation"`
}

type isolationRequest struct {
	Enabled *bool    `json:"enabled"`
	Domains []string `json:"domains"`
}

func (s *Server) createWorkspace(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "") {
		return
	}
	var req workspaceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Name == "" {
		writeErr(w, http.StatusBadRequest, "E_NAME", "name is required")
		return
	}
	if req.Slug == "" {
		req.Slug = slugify(req.Name)
	}
	ws := &domain.Workspace{ID: "ws_" + ulid.Make().String(), Name: req.Name, Slug: req.Slug}
	if err := s.store.CreateWorkspace(r.Context(), ws); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ws)
}

func (s *Server) updateWorkspace(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.requireAdmin(w, r, id) {
		return
	}
	var req workspaceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Isolation != nil && req.Isolation.Enabled == nil {
		// Taken for "off", a slip would drop the walls.
		writeErr(w, http.StatusBadRequest, "E_ISOLATION", "isolation.enabled is required")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" && req.Workdir == nil && req.Instructions == nil && req.Isolation == nil {
		writeErr(w, http.StatusBadRequest, "E_NAME", "name is required")
		return
	}
	if len(name) > 80 {
		writeErr(w, http.StatusBadRequest, "E_NAME", "name is too long")
		return
	}
	var (
		ws  *domain.Workspace
		err error
	)
	if name != "" {
		if ws, err = s.store.UpdateWorkspaceName(r.Context(), id, name); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
	}
	if req.Workdir != nil {
		workdir := strings.TrimSpace(*req.Workdir)
		if len(workdir) > 1024 {
			writeErr(w, http.StatusBadRequest, "E_WORKDIR", "workdir is too long")
			return
		}
		if workdir != "" && !looksAbsolute(workdir) {
			writeErr(w, http.StatusBadRequest, "E_WORKDIR", "workdir must be an absolute path")
			return
		}
		if ws, err = s.store.SetWorkspaceWorkdir(r.Context(), id, workdir); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
	}
	if req.Instructions != nil {
		text := strings.TrimSpace(*req.Instructions)
		if len(text) > 16*1024 {
			writeErr(w, http.StatusBadRequest, "E_INSTRUCTIONS", "instructions are too long")
			return
		}
		if ws, err = s.store.SetWorkspaceInstructions(r.Context(), id, text); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
	}
	if req.Isolation != nil {
		var isolation *domain.Isolation
		if *req.Isolation.Enabled {
			isolation = &domain.Isolation{Domains: []string{}}
			for _, item := range req.Isolation.Domains {
				site := strings.ToLower(strings.TrimSpace(item))
				if site == "" || slices.Contains(isolation.Domains, site) {
					continue
				}
				if !sandbox.ValidDomain(site) {
					writeErr(w, http.StatusBadRequest, "E_DOMAIN", item+" is not a site such as registry.npmjs.org")
					return
				}
				isolation.Domains = append(isolation.Domains, site)
			}
			if len(isolation.Domains) > 100 {
				writeErr(w, http.StatusBadRequest, "E_DOMAIN", "too many sites")
				return
			}
		}
		if ws, err = s.store.SetWorkspaceIsolation(r.Context(), id, isolation); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
	}
	if ws == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "workspace not found")
		return
	}
	writeJSON(w, http.StatusOK, ws)
}

// resolveRunWorkdir points a run with no repository or worktree at its
// workspace directory, so the agent starts in the project instead of an empty
// scratch folder.
func (s *Server) resolveRunWorkdir(ctx context.Context, run *domain.Run) {
	if run.Repo != "" || run.WorktreePath != "" {
		return
	}
	ws, err := s.store.GetWorkspace(ctx, run.WorkspaceID)
	if err != nil || ws == nil {
		return
	}
	run.Workdir = ws.Workdir
}

// looksAbsolute accepts absolute paths for any OS, because the directory lives
// on the execution machine, which may not share the control plane's OS.
func looksAbsolute(path string) bool {
	if strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `\\`) {
		return true
	}
	return len(path) >= 3 && path[1] == ':' && (path[2] == '\\' || path[2] == '/')
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	scope, ok := s.scopeOf(w, r, workspaceID)
	if !ok {
		return
	}
	items := []*domain.Group{}
	for _, id := range scope {
		groups, err := s.store.ListGroups(r.Context(), id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		items = append(items, groups...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type groupRequest struct {
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	var req groupRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Name == "" {
		writeErr(w, http.StatusBadRequest, "E_NAME", "name is required")
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	group := &domain.Group{
		ID: "grp_" + ulid.Make().String(), WorkspaceID: req.WorkspaceID,
		Name: req.Name, Description: req.Description,
	}
	if err := s.store.CreateGroup(r.Context(), group); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, group)
}

// groupFor loads the group in the URL and checks the caller may use it.
func (s *Server) groupFor(w http.ResponseWriter, r *http.Request) *domain.Group {
	group, err := s.store.GetGroup(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return nil
	}
	if group == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "group not found")
		return nil
	}
	if !s.requireWorkspace(w, r, group.WorkspaceID) {
		return nil
	}
	return group
}

func (s *Server) getGroup(w http.ResponseWriter, r *http.Request) {
	found := s.groupFor(w, r)
	if found == nil {
		return
	}
	members, err := s.store.ListGroupMembers(r.Context(), found.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group": found, "members": members})
}

type memberRequest struct {
	AgentID string `json:"agentId"`
	Role    string `json:"role"`
	Duty    string `json:"duty"`
}

func (s *Server) addGroupMember(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	var req memberRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.AgentID == "" {
		writeErr(w, http.StatusBadRequest, "E_AGENT", "agentId is required")
		return
	}
	switch req.Role {
	case "":
		req.Role = domain.RoleImplementer
	case domain.RoleLead, domain.RoleImplementer, domain.RoleReviewer:
	default:
		writeErr(w, http.StatusBadRequest, "E_ROLE", "role must be lead, implementer or reviewer")
		return
	}
	// Built-in backends (claude, codex) are agents without a row.
	if agent, _ := s.store.GetAgent(r.Context(), req.AgentID); agent != nil && !s.agentInWorkspace(agent, group.WorkspaceID) {
		writeErr(w, http.StatusBadRequest, "E_AGENT", "agent not found in this workspace")
		return
	}
	member := &domain.GroupMember{GroupID: group.ID, AgentID: req.AgentID, Role: req.Role, Duty: strings.TrimSpace(req.Duty)}
	if err := s.store.SetGroupMember(r.Context(), member); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, member)
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	var req groupRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeErr(w, http.StatusBadRequest, "E_NAME", "name is required")
		return
	}
	if err := s.store.UpdateGroup(r.Context(), group.ID, strings.TrimSpace(req.Name), req.Description); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	group.Name, group.Description = strings.TrimSpace(req.Name), req.Description
	writeJSON(w, http.StatusOK, group)
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	if running, _ := s.store.ListGroupRuns(r.Context(), "", domain.GroupRunRunning); len(running) > 0 {
		for _, gr := range running {
			if gr.GroupID == group.ID {
				writeErr(w, http.StatusConflict, "E_ACTIVE", "the group is working on a task; cancel it first")
				return
			}
		}
	}
	if err := s.store.DeleteGroup(r.Context(), group.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removeGroupMember(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	if err := s.store.RemoveGroupMember(r.Context(), group.ID, chi.URLParam(r, "agentId")); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listGroupMemories(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	items, err := s.store.ListGroupMemories(r.Context(), group.ID, 200)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.GroupMemory{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) addGroupMemory(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	body := strings.TrimSpace(req.Body)
	if body == "" {
		writeErr(w, http.StatusBadRequest, "E_BODY", "body is required")
		return
	}
	memory := &domain.GroupMemory{GroupID: group.ID, Body: body, Source: "manual"}
	if err := s.store.AddGroupMemory(r.Context(), memory); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, memory)
}

func (s *Server) deleteGroupMemory(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	if err := s.store.DeleteGroupMemory(r.Context(), group.ID, chi.URLParam(r, "memoryId")); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, " ", "-")
	return value
}

// openBindings leaves out bindings of stopped workspaces, whose events wait
// until the workspace is restored.
func (s *Server) openBindings(ctx context.Context, bindings []*domain.ResourceBinding) []*domain.ResourceBinding {
	open := make([]*domain.ResourceBinding, 0, len(bindings))
	for _, b := range bindings {
		if ws, err := s.store.GetWorkspace(ctx, b.WorkspaceID); err == nil && ws != nil && ws.DisabledAt != nil {
			continue
		}
		open = append(open, b)
	}
	return open
}

// workspaceLifecycleErr maps the store's refusals to stop or delete a
// workspace onto responses.
func writeWorkspaceLifecycleErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrWorkspaceBusy):
		writeErr(w, http.StatusConflict, "E_BUSY", err.Error())
	case errors.Is(err, store.ErrWorkspaceKept):
		writeErr(w, http.StatusConflict, "E_KEPT", err.Error())
	case errors.Is(err, store.ErrWorkspaceActive):
		writeErr(w, http.StatusConflict, "E_ACTIVE", err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
	}
}

// workspaceFor reads the workspace in the URL for an admin, or writes why not.
func (s *Server) workspaceFor(w http.ResponseWriter, r *http.Request) *domain.Workspace {
	id := chi.URLParam(r, "id")
	if !s.requireAdmin(w, r, id) {
		return nil
	}
	ws, err := s.store.GetWorkspace(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return nil
	}
	if ws == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "workspace not found")
		return nil
	}
	return ws
}

// disableWorkspace stops a workspace: hidden, with syncing and automations
// paused, until it is restored or deleted for good.
func (s *Server) disableWorkspace(w http.ResponseWriter, r *http.Request) {
	ws := s.workspaceFor(w, r)
	if ws == nil {
		return
	}
	if err := s.store.DisableWorkspace(r.Context(), ws.ID); err != nil {
		writeWorkspaceLifecycleErr(w, err)
		return
	}
	ws, _ = s.store.GetWorkspace(r.Context(), ws.ID)
	writeJSON(w, http.StatusOK, ws)
}

func (s *Server) enableWorkspace(w http.ResponseWriter, r *http.Request) {
	ws := s.workspaceFor(w, r)
	if ws == nil {
		return
	}
	if err := s.store.EnableWorkspace(r.Context(), ws.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	ws, _ = s.store.GetWorkspace(r.Context(), ws.ID)
	writeJSON(w, http.StatusOK, ws)
}

// workspaceContents counts what deleting the workspace takes with it.
func (s *Server) workspaceContents(w http.ResponseWriter, r *http.Request) {
	ws := s.workspaceFor(w, r)
	if ws == nil {
		return
	}
	counts, err := s.store.CountWorkspaceContents(r.Context(), ws.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, counts)
}

// deleteWorkspace deletes a stopped workspace and everything in it for good.
// The name must be repeated as ?confirm=, so a stray request deletes nothing.
func (s *Server) deleteWorkspace(w http.ResponseWriter, r *http.Request) {
	ws := s.workspaceFor(w, r)
	if ws == nil {
		return
	}
	if r.URL.Query().Get("confirm") != ws.Name {
		writeErr(w, http.StatusBadRequest, "E_CONFIRM", "confirm with the workspace name")
		return
	}
	if err := s.store.PurgeWorkspace(r.Context(), ws.ID); err != nil {
		writeWorkspaceLifecycleErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
