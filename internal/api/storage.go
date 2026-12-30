package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/OpenSlash/tandemesh/internal/store"
)

// runRetentionChoices are the days a run's details may be kept; 0 is forever.
// Nothing shorter than a month, because deleting cannot be undone.
var runRetentionChoices = []int{0, 30, 90, 180}

type retentionChoice struct {
	Days int `json:"days"`
	// Runs is how many runs would lose their details now.
	Runs int `json:"runs"`
}

type storageStatus struct {
	SizeBytes int64 `json:"sizeBytes"`
	// FreeBytes is reused for new data; only compacting gives it back.
	FreeBytes        int64             `json:"freeBytes"`
	Compactable      bool              `json:"compactable"`
	RunRetentionDays int               `json:"runRetentionDays"`
	Choices          []retentionChoice `json:"choices"`
}

type storageRequest struct {
	RunRetentionDays *int `json:"runRetentionDays"`
}

// getStorage reports the database's size and what each retention would clear.
func (s *Server) getStorage(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "ws_default") {
		return
	}
	s.writeStorage(w, r)
}

func (s *Server) writeStorage(w http.ResponseWriter, r *http.Request) {
	var (
		out storageStatus
		err error
	)
	if out.SizeBytes, out.FreeBytes, out.Compactable, err = s.store.StorageSize(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if out.RunRetentionDays, err = s.store.RunRetentionDays(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	for _, days := range runRetentionChoices {
		choice := retentionChoice{Days: days}
		if days > 0 {
			if choice.Runs, err = s.store.CountClearableRuns(r.Context(), time.Now().AddDate(0, 0, -days)); err != nil {
				writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
				return
			}
		}
		out.Choices = append(out.Choices, choice)
	}
	writeJSON(w, http.StatusOK, out)
}

// putStorage sets the retention and starts clearing right away.
func (s *Server) putStorage(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "ws_default") {
		return
	}
	var req storageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BAD_REQUEST", err.Error())
		return
	}
	if req.RunRetentionDays == nil || !slices.Contains(runRetentionChoices, *req.RunRetentionDays) {
		writeErr(w, http.StatusBadRequest, "E_RETENTION", "runRetentionDays must be 0, 30, 90 or 180")
		return
	}
	if err := s.store.SetRunRetentionDays(r.Context(), *req.RunRetentionDays); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.log.Info("run retention changed", "days", *req.RunRetentionDays, "user", userOf(r))
	if err := s.store.Audit(r.Context(), userOf(r), "storage.retention", "", r.RemoteAddr, map[string]any{"days": *req.RunRetentionDays}); err != nil {
		s.log.Warn("audit run retention", "error", err)
	}
	select {
	case s.housekeepNow <- struct{}{}:
	default:
	}
	s.writeStorage(w, r)
}

// compactStorage gives the database's free space back to the disk.
func (s *Server) compactStorage(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "ws_default") {
		return
	}
	if err := s.store.Compact(r.Context()); err != nil {
		if errors.Is(err, store.ErrNotCompactable) {
			writeErr(w, http.StatusConflict, "E_NOT_COMPACTABLE", err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.writeStorage(w, r)
}
