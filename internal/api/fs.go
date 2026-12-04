package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/dirlist"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

// listDirectories is the folder picker for a conversation's working folder.
// With machineId the listing comes from that machine's agentd, since the
// conversation runs there; without one it lists the plane's own disk, which
// is the same machine only for the desktop app.
func (s *Server) listDirectories(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	machineID := strings.TrimSpace(r.URL.Query().Get("machineId"))
	if machineID == "" {
		listing, err := dirlist.List(path)
		if err != nil {
			writeDirError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, listing)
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
	job, err := s.createMachineJob(r.Context(), machineID, domain.MachineJobListDirs, domain.ListDirs{Path: path})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	done, err := s.awaitMachineJob(r.Context(), job.ID, 15*time.Second)
	if err != nil {
		writeErr(w, http.StatusGatewayTimeout, "E_MACHINE", machine.Name+": "+err.Error())
		return
	}
	if done.Status == "failed" {
		if strings.Contains(done.Error, "unknown machine job kind") {
			writeErr(w, http.StatusConflict, "E_AGENTD_OUTDATED", "agentd on "+machine.Name+" is too old to browse folders; upgrade it from Machines")
			return
		}
		writeErr(w, http.StatusBadRequest, "E_PATH", done.Error)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(done.Result)
}

func writeDirError(w http.ResponseWriter, err error) {
	if errors.Is(err, dirlist.ErrNotDir) {
		writeErr(w, http.StatusBadRequest, "E_PATH", "not a directory")
		return
	}
	writeErr(w, http.StatusForbidden, "E_PATH", err.Error())
}

type fileEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Rel  string `json:"rel"`
}

// listFiles returns workspace files for @-mentions in the conversation input.
func (s *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	root := strings.TrimSpace(r.URL.Query().Get("path"))
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("query")))
	if root == "" {
		writeErr(w, http.StatusBadRequest, "E_PATH", "path is required")
		return
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		writeErr(w, http.StatusBadRequest, "E_PATH", "not a directory")
		return
	}
	entries := []fileEntry{}
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || len(entries) >= 80 {
			return nil
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "dist" || name == "build" || name == ".git") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		if query != "" && !strings.Contains(strings.ToLower(rel), query) {
			return nil
		}
		entries = append(entries, fileEntry{Name: entry.Name(), Path: path, Rel: filepath.ToSlash(rel)})
		return nil
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": entries})
}
