package api

import (
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// conversationFiles lists a folder under the conversation's working folder,
// on the machine it runs on.
func (s *Server) conversationFiles(w http.ResponseWriter, r *http.Request) {
	s.conversationFolder(w, r, false)
}

// conversationFile returns a file's text under the conversation's folder.
func (s *Server) conversationFile(w http.ResponseWriter, r *http.Request) {
	s.conversationFolder(w, r, true)
}

func (s *Server) conversationFolder(w http.ResponseWriter, r *http.Request, read bool) {
	c, err := s.store.GetConversation(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if c == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	s.directFiles(w, r, c.WorkspaceID, c.MachineID, c.CWD, read, false)
}

// terminalFiles lists a folder under the one the terminal was opened in.
func (s *Server) terminalFiles(w http.ResponseWriter, r *http.Request) {
	s.terminalFolder(w, r, false)
}

// terminalFile returns a file's text under the terminal's folder.
func (s *Server) terminalFile(w http.ResponseWriter, r *http.Request) {
	s.terminalFolder(w, r, true)
}

func (s *Server) terminalFolder(w http.ResponseWriter, r *http.Request, read bool) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal not found")
		return
	}
	s.directFiles(w, r, t.WorkspaceID, t.MachineID, t.Cwd, read, true)
}

func (s *Server) directFiles(w http.ResponseWriter, r *http.Request, workspace, machineID, cwd string, read, terminal bool) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.requireWorkspace(w, r, workspace) {
		return
	}
	if strings.TrimSpace(cwd) == "" {
		writeErr(w, http.StatusConflict, "E_NO_FOLDER", "the session has no working folder")
		return
	}
	path := r.URL.Query().Get("path")
	if len(path) > 4096 || strings.ContainsRune(path, 0) {
		writeErr(w, http.StatusBadRequest, "E_PATH", "invalid path")
		return
	}
	machine, err := s.store.GetMachine(r.Context(), machineID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if machine == nil || machine.Status != "online" {
		writeErr(w, http.StatusConflict, "E_MACHINE_OFFLINE", "the machine is not online")
		return
	}
	if terminal && slices.Contains(machine.Labels, TerminalOffLabel) {
		writeErr(w, http.StatusForbidden, "E_TERMINAL_OFF", "remote terminals disabled")
		return
	}
	result, ok := s.askMachine(w, r, machineID, domain.MachineJobDirectFiles, domain.DirectFilesRequest{CWD: cwd, Path: path, Read: read}, "upgrade agentd to browse files", "E_PATH")
	if ok {
		writeJSON(w, http.StatusOK, result)
	}
}
