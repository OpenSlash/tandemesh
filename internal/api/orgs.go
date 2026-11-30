package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (s *Server) listWorkspaces(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListWorkspaces(r.Context())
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
	name := strings.TrimSpace(req.Name)
	if name == "" && req.Workdir == nil {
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
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	items, err := s.store.ListGroups(r.Context(), workspaceID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.Group{}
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

func (s *Server) getGroup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	groups, err := s.store.ListGroups(r.Context(), "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	var found *domain.Group
	for _, g := range groups {
		if g.ID == id {
			found = g
			break
		}
	}
	if found == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "group not found")
		return
	}
	members, err := s.store.ListGroupMembers(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group": found, "members": members})
}

type memberRequest struct {
	AgentID string `json:"agentId"`
	Role    string `json:"role"`
}

func (s *Server) addGroupMember(w http.ResponseWriter, r *http.Request) {
	var req memberRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.AgentID == "" {
		writeErr(w, http.StatusBadRequest, "E_AGENT", "agentId is required")
		return
	}
	member := &domain.GroupMember{GroupID: chi.URLParam(r, "id"), AgentID: req.AgentID, Role: req.Role}
	if err := s.store.AddGroupMember(r.Context(), member); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, member)
}

func slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, " ", "-")
	return value
}
