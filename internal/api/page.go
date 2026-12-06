package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/OpenSlash/tandemesh/internal/store"
)

// pageOf reads the limit and cursor query parameters of a list request.
func pageOf(r *http.Request) store.Page {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	return store.Page{Limit: limit, Cursor: r.URL.Query().Get("cursor")}
}

// scopeOf resolves a workspace query value to the workspaces a list may
// show: every workspace the user can access for "all", else the one named,
// which must be accessible. It writes the error response when it returns
// false.
func (s *Server) scopeOf(w http.ResponseWriter, r *http.Request, workspaceID string) ([]string, bool) {
	if workspaceID != "all" {
		if !s.requireWorkspace(w, r, workspaceID) {
			return nil, false
		}
		return []string{workspaceID}, true
	}
	workspaces, err := s.store.ListWorkspaces(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return nil, false
	}
	ids := []string{}
	for _, ws := range workspaces {
		if s.allowWorkspace(r.Context(), ws.ID) {
			ids = append(ids, ws.ID)
		}
	}
	return ids, true
}

// writeListErr reports a failed list query: a cursor the store did not
// issue is the caller's mistake.
func writeListErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrBadCursor) {
		writeErr(w, http.StatusBadRequest, "E_CURSOR", "invalid cursor")
		return
	}
	writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
}

// writePage writes one page of a list under key, with the cursor of the
// next page when there is one.
func writePage[T any](w http.ResponseWriter, key string, items []T, next string) {
	if items == nil {
		items = []T{}
	}
	body := map[string]any{key: items}
	if next != "" {
		body["nextCursor"] = next
	}
	writeJSON(w, http.StatusOK, body)
}
