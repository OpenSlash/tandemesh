package api

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
)

const maxDirectName = 80

type renameTerminalRequest struct {
	Name *string `json:"name"`
}

type renameConversationRequest struct {
	Title string `json:"title"`
}

// directName tidies a name a person typed, or answers that it is too long.
func directName(w http.ResponseWriter, raw string) (string, bool) {
	name := strings.Join(strings.Fields(raw), " ")
	if utf8.RuneCountInString(name) > maxDirectName {
		writeErr(w, http.StatusBadRequest, "E_NAME", "the name is longer than 80 characters")
		return "", false
	}
	return name, true
}

func (s *Server) renameTerminalSession(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if !s.requireWorkspace(w, r, t.WorkspaceID) {
		return
	}
	var req renameTerminalRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	// An empty name clears it, so a missing one must not pass for it.
	if req.Name == nil {
		writeErr(w, http.StatusBadRequest, "E_NAME", "name is required")
		return
	}
	name, ok := directName(w, *req.Name)
	if !ok {
		return
	}
	if err := s.store.RenameTerminalSession(r.Context(), t.ID, name); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.terminalChanged(r.Context(), t.ID)
	t.Name = name
	if err := s.attachProgramStatus(r.Context(), t); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) renameConversation(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetConversation(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if c == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	if !s.requireWorkspace(w, r, c.WorkspaceID) {
		return
	}
	var req renameConversationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	title, ok := directName(w, req.Title)
	if !ok {
		return
	}
	if title == "" {
		writeErr(w, http.StatusBadRequest, "E_TITLE", "title is required")
		return
	}
	if err := s.store.RenameConversation(r.Context(), c.ID, title); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	c.Title = title
	s.describeLive(c)
	writeJSON(w, http.StatusOK, c)
}
