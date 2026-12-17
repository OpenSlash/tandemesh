package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (s *Server) listPlatformComments(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	if !s.requireWorkspace(w, r, task.WorkspaceID) {
		return
	}
	items, err := s.store.ListExternalComments(r.Context(), task.ID, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.ExternalComment{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type platformCommentRequest struct {
	Body     string `json:"body"`
	ThreadID string `json:"threadId"`
}

func (s *Server) addPlatformComment(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	if !s.requireWorkspace(w, r, task.WorkspaceID) {
		return
	}
	var req platformCommentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" {
		writeErr(w, http.StatusBadRequest, "E_FIELDS", "body is required")
		return
	}
	comment, url, err := s.postPlatformComment(r.Context(), task, req.Body, req.ThreadID)
	if err != nil {
		writePlatformCommentErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"comment": comment, "url": url})
}

// platformCommentErr is why a comment could not be posted to the platform,
// with the response it maps to.
type platformCommentErr struct {
	status  int
	code    string
	message string
}

func (e *platformCommentErr) Error() string { return e.message }

func writePlatformCommentErr(w http.ResponseWriter, err error) {
	var failed *platformCommentErr
	if errors.As(err, &failed) {
		writeErr(w, failed.status, failed.code, failed.message)
		return
	}
	writeErr(w, http.StatusInternalServerError, "E_COMMENT", err.Error())
}

// postPlatformComment posts a comment to the task's platform as the member
// when they have their own credential, and records it as sent.
func (s *Server) postPlatformComment(ctx context.Context, task *domain.Task, body, threadID string) (*domain.ExternalComment, string, error) {
	ad, ok := s.integrations.Get(task.Provider)
	if !ok || ad.Work == nil {
		return nil, "", &platformCommentErr{http.StatusBadRequest, "E_UNSUPPORTED", "provider does not support comments"}
	}
	connectionID := s.taskConnectionID(ctx, task)
	if threadID != "" {
		threads, _ := s.store.ListCommentThreads(ctx, task.ID)
		found := false
		for _, thread := range threads {
			if thread.ID == threadID {
				found = true
				break
			}
		}
		if !found {
			return nil, "", &platformCommentErr{http.StatusNotFound, "E_THREAD", "comment thread not found"}
		}
		if !s.store.WritebackAllowed(ctx, task.Provider, connectionID, task.Instance) {
			return nil, "", &platformCommentErr{http.StatusConflict, "E_READ_ONLY", "binding is read-only"}
		}
	}
	cred := s.providerCredential(ctx, task.Provider, connectionID)
	if personal, ok := s.memberCredential(ctx, task); ok {
		cred = personal
	}
	ref := domain.WorkRef{
		Provider: task.Provider, Instance: task.Instance, Type: task.WorkType,
		ID: task.WorkID, URL: task.URL, Revision: task.Revision,
	}
	commentID := "pc_" + ulid.Make().String()
	delivery := &domain.CommentDelivery{
		ID: "cd_" + ulid.Make().String(), WorkspaceID: task.WorkspaceID, TaskID: task.ID,
		CommentID: commentID, Provider: task.Provider, Status: "pending", Attempts: 1,
	}
	_ = s.store.UpsertCommentDelivery(ctx, delivery)
	url, err := ad.Work.Comment(ctx, ref, cred, body)
	if err != nil {
		delivery.Status = commentFailureStatus(err)
		delivery.Error = err.Error()
		_ = s.store.UpsertCommentDelivery(ctx, delivery)
		return nil, "", &platformCommentErr{http.StatusBadGateway, "E_COMMENT", err.Error()}
	}
	delivery.Status = "sent"
	delivery.ExternalID = url
	_ = s.store.UpsertCommentDelivery(ctx, delivery)
	comment := &domain.ExternalComment{
		ID: commentID, TaskID: task.ID, Provider: task.Provider,
		ExternalID: url, Author: "me", Body: body, ThreadID: threadID,
		Direction: "outbound", AuthorMemberID: "me",
	}
	if err := s.store.UpsertExternalComment(ctx, comment); err != nil {
		return nil, "", &platformCommentErr{http.StatusInternalServerError, "E_DB", err.Error()}
	}
	return comment, url, nil
}

func (s *Server) listCommentThreads(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	if !s.requireWorkspace(w, r, task.WorkspaceID) {
		return
	}
	threads, err := s.store.ListCommentThreads(r.Context(), task.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	comments, _ := s.store.ListExternalComments(r.Context(), task.ID, 200)
	grouped := map[string][]*domain.ExternalComment{}
	for _, comment := range comments {
		grouped[comment.ThreadID] = append(grouped[comment.ThreadID], comment)
	}
	if threads == nil {
		threads = []*domain.CommentThread{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": threads, "comments": grouped})
}

func (s *Server) resolveCommentThread(w http.ResponseWriter, r *http.Request) {
	threads, err := s.store.ListCommentThreads(r.Context(), chi.URLParam(r, "taskId"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	var target *domain.CommentThread
	for _, thread := range threads {
		if thread.ID == chi.URLParam(r, "threadId") {
			target = thread
			break
		}
	}
	if target == nil {
		writeErr(w, http.StatusNotFound, "E_THREAD", "comment thread not found")
		return
	}
	var req struct {
		Resolved bool `json:"resolved"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if err := s.store.SetCommentThreadResolved(r.Context(), target.ID, req.Resolved); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"resolved": req.Resolved})
}

func commentFailureStatus(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "uncertain"
	}
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "timeout") || strings.Contains(text, "deadline") || strings.Contains(text, "connection reset") {
		return "uncertain"
	}
	return "failed"
}

func (s *Server) listCommentDeliveries(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	if !s.requireWorkspace(w, r, task.WorkspaceID) {
		return
	}
	items, err := s.store.ListCommentDeliveries(r.Context(), task.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.CommentDelivery{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
