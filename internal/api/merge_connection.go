package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/store"
)

// mergeConnection moves a source connection's bindings and automations onto a
// target connection of the same provider, then deletes the source. Bindings
// keep their workspaces; one that duplicates a target binding is dropped.
func (s *Server) mergeConnection(w http.ResponseWriter, r *http.Request) {
	target, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || target == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "target connection not found")
		return
	}
	source, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "source"))
	if err != nil || source == nil || source.Provider != target.Provider || source.ID == target.ID {
		writeErr(w, http.StatusBadRequest, "E_SOURCE", "source connection is not compatible")
		return
	}
	existing := map[string]bool{}
	targetBindings, _ := s.store.ListConnectionBindings(r.Context(), target.ID)
	for _, b := range targetBindings {
		existing[b.WorkspaceID+"\x00"+b.ExternalID] = true
	}
	moved := 0
	sourceBindings, _ := s.store.ListConnectionBindings(r.Context(), source.ID)
	for _, b := range sourceBindings {
		key := b.WorkspaceID + "\x00" + b.ExternalID
		if existing[key] {
			continue
		}
		b.ConnectionID = target.ID
		if err := s.store.UpsertBinding(r.Context(), b); err != nil {
			if errors.Is(err, store.ErrBindingTakeoverActive) {
				writeBindingUpsertError(w, err)
				return
			}
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		existing[key] = true
		moved++
	}
	if automations, err := s.store.ListConnectionAutomations(r.Context(), source.ID); err == nil {
		for _, a := range automations {
			a.ConnectionID = target.ID
			// The merge deliberately assigns the successor connection.
			a.ConnectionInferred = false
			_ = s.store.UpsertAutomation(r.Context(), a)
		}
	}
	// Remaining duplicates go with the source.
	if _, err := s.store.DeleteConnection(r.Context(), source.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if s.vault != nil {
		_, _ = s.vault.Delete(r.Context(), source.Provider, source.ID)
		_, _ = s.vault.Delete(r.Context(), source.Provider, "webhook:"+source.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"moved": moved, "connection": target})
}
