package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// maxRunMessage bounds what one message to a working agent may hold. Pasted
// images are part of its text.
const maxRunMessage = 900 << 10

// takesMessages are the states in which a run's machine asks for messages.
var takesMessages = []domain.RunStatus{domain.RunLeased, domain.RunPreparing, domain.RunRunning, domain.RunWaitingApproval}

// messageRun tells a run's agent something while it works. The run's machine
// fetches it with the run's status and reports what became of it.
func (s *Server) messageRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if run == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "run not found")
		return
	}
	if !s.requireWorkspace(w, r, run.WorkspaceID) {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if strings.TrimSpace(req.Text) == "" || len(req.Text) > maxRunMessage {
		writeErr(w, http.StatusBadRequest, "E_TEXT", "text is required and must be at most 900 KB")
		return
	}
	if !slices.Contains(takesMessages, run.Status) {
		writeErr(w, http.StatusConflict, "E_STATE", "the run's agent is not working")
		return
	}
	by := s.actingUser(r)
	m := &domain.AgentMessage{
		WorkspaceID: run.WorkspaceID, TaskID: run.TaskID, RunID: run.ID,
		Sender: by, Recipient: run.ID, Type: domain.MessageToRunning, Body: req.Text,
	}
	if err := s.store.SendAgentMessage(r.Context(), m); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if _, err := s.store.AppendEvent(r.Context(), run.ID, domain.EventRunMessage, map[string]any{
		"id": m.ID, "text": req.Text, "by": by,
	}); err != nil {
		s.log.Warn("append run message", "run", run.ID, "err", err)
	}
	if run.SessionID != "" {
		if _, err := s.store.AppendSessionMessage(r.Context(), &domain.SessionMessage{
			SessionID: run.SessionID, RunID: run.ID, Role: "user", Kind: "text", Text: req.Text,
		}); err != nil {
			s.log.Warn("append session message", "run", run.ID, "err", err)
		}
	}
	// The run may have ended since it was read; then nobody asks any more.
	if now, err := s.store.GetRun(r.Context(), run.ID); err == nil && now != nil {
		switch now.Status {
		case domain.RunSucceeded, domain.RunFailed:
			s.settleRunMessages(r.Context(), now)
		case domain.RunCancelled:
			s.dropRunMessages(r.Context(), run.ID)
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"id": m.ID})
}

type runMessage struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func (s *Server) pendingRunMessages(ctx context.Context, runID string) ([]runMessage, error) {
	pending, err := s.store.PendingRunMessages(ctx, runID)
	if err != nil {
		return nil, err
	}
	out := make([]runMessage, 0, len(pending))
	for _, m := range pending {
		out = append(out, runMessage{ID: m.ID, Text: m.Body})
	}
	return out, nil
}

// recordRunMessage closes a message its agent took, or could not take. In a
// chat the latter stays open: it is the next thing the agent is asked.
func (s *Server) recordRunMessage(ctx context.Context, runID, event string, payload map[string]any) {
	switch event {
	case domain.EventRunMessageDelivered:
	case domain.EventRunMessageMissed:
		if run, err := s.store.GetRun(ctx, runID); err != nil || run == nil || run.Role == "chat" {
			return
		}
	default:
		return
	}
	id, _ := payload["id"].(string)
	if _, err := s.store.SettleRunMessage(ctx, runID, id); err != nil {
		s.log.Warn("settle run message", "run", runID, "message", id, "err", err)
	}
}

// settleRunMessages deals with the messages a run ended without taking. A
// chat goes on with them; elsewhere they are recorded as missed.
func (s *Server) settleRunMessages(ctx context.Context, run *domain.Run) {
	pending, err := s.store.PendingRunMessages(ctx, run.ID)
	if err != nil {
		s.log.Warn("load run messages", "run", run.ID, "err", err)
		return
	}
	var texts []string
	by := ""
	for _, m := range pending {
		if ok, err := s.store.SettleRunMessage(ctx, run.ID, m.ID); err != nil || !ok {
			continue
		}
		if run.Role == "chat" {
			texts, by = append(texts, m.Body), m.Sender
			continue
		}
		s.missRunMessage(ctx, run.ID, m.ID)
	}
	if len(texts) == 0 {
		return
	}
	sess, err := s.store.GetAgentSession(ctx, run.SessionID)
	if err != nil || sess == nil || sess.Status == "closed" {
		return
	}
	// The transcript has them since they were sent.
	if _, err := s.startSessionRun(ctx, sess, sessionRunRequest{
		Prompt: strings.Join(texts, "\n\n"), AgentID: run.AgentID, SkipUserMessage: true,
	}, by); err != nil {
		s.log.Warn("go on with messages", "session", sess.ID, "err", err)
	}
}

// dropRunMessages closes the messages of a run somebody stopped.
func (s *Server) dropRunMessages(ctx context.Context, runID string) {
	pending, err := s.store.PendingRunMessages(ctx, runID)
	if err != nil {
		s.log.Warn("load run messages", "run", runID, "err", err)
		return
	}
	for _, m := range pending {
		if ok, err := s.store.SettleRunMessage(ctx, runID, m.ID); err == nil && ok {
			s.missRunMessage(ctx, runID, m.ID)
		}
	}
}

func (s *Server) missRunMessage(ctx context.Context, runID, id string) {
	if _, err := s.store.AppendEvent(ctx, runID, domain.EventRunMessageMissed, map[string]any{
		"id": id, "reason": domain.MessageLate,
	}); err != nil {
		s.log.Warn("append missed message", "run", runID, "err", err)
	}
}
