package api

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// Notifications of these types only inform: work is done. All others also
// wait on a person, so Needs you lists them, until they are dealt with.
//
// A notification's title names only what it is about, such as a task or a
// tool; its type says what happened, and each client words that in its
// reader's language. The plane cannot: it does not know who will read it.
const (
	noticeRunDone       = "run.succeeded"
	noticeHandedBack    = "run.handed_back"
	noticeRecovered     = "automation.recovered"
	noticeGroupDone     = "group.succeeded"
	noticeTerminalError = "terminal.error"
)

var noticeTypes = []string{noticeRunDone, noticeRecovered, noticeGroupDone, noticeTerminalError}

func (s *Server) pushNotification(ctx context.Context, workspaceID, typ, title, body, link string) {
	if workspaceID == "" {
		return
	}
	notification := &domain.Notification{
		ID:          "ntf_" + ulid.Make().String(),
		WorkspaceID: workspaceID,
		Type:        typ,
		Title:       title,
		Body:        body,
		Link:        link,
	}
	if err := s.store.CreateNotification(ctx, notification); err != nil {
		s.log.Warn("create notification", "err", err)
	}
}

func (s *Server) listNotifications(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspaceId")
	if workspaceID == "" {
		writeErr(w, http.StatusBadRequest, "E_WORKSPACE", "workspaceId is required")
		return
	}
	scope, ok := s.scopeOf(w, r, workspaceID)
	if !ok {
		return
	}
	items, next, err := s.store.ListNotifications(r.Context(), scope, s.actingUser(r), r.URL.Query().Get("unread") == "1", pageOf(r), noticeTypes...)
	if err != nil {
		writeListErr(w, err)
		return
	}
	writePage(w, "notifications", items, next)
}

func (s *Server) markNotificationRead(w http.ResponseWriter, r *http.Request) {
	if err := s.store.MarkNotificationRead(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "read"})
}

func (s *Server) markAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspaceId")
	if workspaceID == "" {
		writeErr(w, http.StatusBadRequest, "E_WORKSPACE", "workspaceId is required")
		return
	}
	if workspaceID == "all" {
		workspaces, err := s.store.ListWorkspaces(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		for _, workspace := range workspaces {
			if !s.allowWorkspace(r.Context(), workspace.ID) {
				continue
			}
			_ = s.store.MarkAllNotificationsRead(r.Context(), workspace.ID, noticeTypes...)
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	if err := s.store.MarkAllNotificationsRead(r.Context(), workspaceID, noticeTypes...); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
