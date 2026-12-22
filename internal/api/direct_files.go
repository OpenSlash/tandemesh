package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// conversationFiles lists a folder under the conversation's working folder,
// on the machine it runs on.
func (s *Server) conversationFiles(w http.ResponseWriter, r *http.Request) {
	s.directFiles(w, r, false)
}

// conversationFile returns a file's text under the conversation's folder.
func (s *Server) conversationFile(w http.ResponseWriter, r *http.Request) {
	s.directFiles(w, r, true)
}

func (s *Server) directFiles(w http.ResponseWriter, r *http.Request, read bool) {
	w.Header().Set("Cache-Control", "no-store")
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
	if strings.TrimSpace(c.CWD) == "" {
		writeErr(w, http.StatusConflict, "E_NO_FOLDER", "the conversation has no working folder")
		return
	}
	path := r.URL.Query().Get("path")
	if len(path) > 4096 || strings.ContainsRune(path, 0) {
		writeErr(w, http.StatusBadRequest, "E_PATH", "invalid path")
		return
	}
	machine, err := s.store.GetMachine(r.Context(), c.MachineID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if machine == nil || machine.Status != "online" {
		writeErr(w, http.StatusConflict, "E_MACHINE_OFFLINE", "the machine is not online")
		return
	}
	result, ok := s.askMachine(w, r, c.MachineID, domain.MachineJobDirectFiles, domain.DirectFilesRequest{CWD: c.CWD, Path: path, Read: read}, "upgrade agentd to browse files", "E_PATH")
	if ok {
		writeJSON(w, http.StatusOK, result)
	}
}
