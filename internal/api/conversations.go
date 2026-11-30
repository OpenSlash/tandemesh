package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/history"
	"github.com/OpenSlash/tandemesh/internal/runtimebroker"
	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"
)

// listNativeProcesses exposes provider CLI processes for explicit takeover.
func (s *Server) listNativeProcesses(w http.ResponseWriter, r *http.Request) {
	runtimeID := strings.TrimSpace(r.URL.Query().Get("runtime"))
	writeJSON(w, http.StatusOK, map[string]any{"items": runtimebroker.ScanNative(runtimeID)})
}

// nativeTakeover closes a provider-native owner process so the broker can
// resume the conversation. This is destructive and must be user-confirmed.
func (s *Server) nativeTakeover(w http.ResponseWriter, r *http.Request) {
	conversation, err := s.store.GetConversation(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conversation == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	var req struct {
		PID int `json:"pid"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	found := false
	for _, process := range runtimebroker.ScanNative(conversation.Provider) {
		if process.PID == req.PID {
			found = true
			break
		}
	}
	if !found {
		writeErr(w, http.StatusNotFound, "E_PROCESS", "native process not found for this runtime")
		return
	}
	if err := runtimebroker.KillNative(req.PID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_KILL", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"killed": true, "pid": req.PID})
}

// conversationRuntime reports the runtime capabilities and the current
// provider-native owner for a conversation.
func (s *Server) conversationRuntime(w http.ResponseWriter, r *http.Request) {
	conversation, err := s.store.GetConversation(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conversation == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	adapter := runtimebroker.NewRegistry().For(conversation.Provider)
	owner := adapter.DetectOwner(runtimebroker.Binding{
		ConversationID: conversation.ID,
		RuntimeID:      conversation.Provider,
		BackendSession: conversation.BackendSessionID,
		CWD:            conversation.CWD,
		HostID:         conversation.HostID,
	}, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"capabilities": adapter.Capabilities(),
		"owner":        owner,
	})
}

// conversationTranscript returns the provider-native rollout transcript for
// read-only display while an external client owns the writer.
func (s *Server) conversationTranscript(w http.ResponseWriter, r *http.Request) {
	conversation, err := s.store.GetConversation(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conversation == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	items := []history.TranscriptMessage{}
	if conversation.BackendSessionID != "" {
		home, homeErr := os.UserHomeDir()
		if homeErr == nil {
			scanned, scanErr := history.TranscriptForSession(home, conversation.Provider, conversation.BackendSessionID, 200)
			if scanErr != nil {
				writeErr(w, http.StatusInternalServerError, "E_TRANSCRIPT", scanErr.Error())
				return
			}
			items = scanned
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "readOnly": true})
}

// listConversations returns conversations across agents.
func (s *Server) listConversations(w http.ResponseWriter, r *http.Request) {
	workspaceID := strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	items, err := s.store.ListConversations(r.Context(), workspaceID, "", 200)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// listAgentConversations returns persistent conversations for one agent.
func (s *Server) listAgentConversations(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	workspaceID := strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	items, err := s.store.ListConversations(r.Context(), workspaceID, agentID, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type createConversationRequest struct {
	WorkspaceID      string `json:"workspaceId"`
	MachineID        string `json:"machineId"`
	RuntimeID        string `json:"runtimeId"`
	Title            string `json:"title"`
	Provider         string `json:"provider"`
	CWD              string `json:"cwd"`
	BackendSessionID string `json:"backendSessionId"`
	SandboxMode      string `json:"sandboxMode"`
}

// createAgentConversation creates a persisted conversation and starts a live
// host bound to it.
func (s *Server) createAgentConversation(w http.ResponseWriter, r *http.Request) {
	agentID := chi.URLParam(r, "id")
	agent, err := s.store.GetAgent(r.Context(), agentID)
	if err != nil || agent == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "agent not found")
		return
	}
	var req createConversationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = agent.WorkspaceID
	}
	provider := strings.ToLower(strings.TrimSpace(req.RuntimeID))
	if provider == "" {
		provider = strings.ToLower(strings.TrimSpace(req.Provider))
	}
	if provider == "" {
		provider = strings.ToLower(agent.Backend)
	}
	machineID := strings.TrimSpace(agent.MachineID)
	if machineID == "" {
		machineID = strings.TrimSpace(req.MachineID)
	}
	if req.MachineID != "" && machineID != "" && req.MachineID != machineID {
		writeErr(w, http.StatusBadRequest, "E_RUNTIME", "agent does not belong to the selected host")
		return
	}
	preset := conversationPreset(provider)
	if req.Title == "" {
		req.Title = agent.Name + " chat"
	}
	now := time.Now().UTC()
	hostID := "live-" + ulid.Make().String()
	conversation := &domain.Conversation{
		ID:               "conv-" + ulid.Make().String(),
		WorkspaceID:      req.WorkspaceID,
		AgentID:          agentID,
		MachineID:        machineID,
		RuntimeID:        provider,
		Title:            req.Title,
		Provider:         provider,
		BackendSessionID: req.BackendSessionID,
		HostID:           hostID,
		CWD:              req.CWD,
		Status:           "active",
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.store.CreateConversation(r.Context(), conversation); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	// Bind before spawning: the live host sends its first keepalive immediately.
	s.live.bindConversation(hostID, conversation.ID)
	if _, err := s.startLiveHostProcess(liveProcessRequest{
		HostID:         hostID,
		ConversationID: conversation.ID,
		Name:           req.Title,
		CWD:            req.CWD,
		Transport:      preset.transport,
		Command:        preset.command,
		Args:           preset.args,
		Thread:         req.BackendSessionID,
		SandboxMode:    req.SandboxMode,
	}); err != nil {
		_ = s.store.CloseConversation(r.Context(), conversation.ID)
		writeErr(w, http.StatusInternalServerError, "E_LIVE", err.Error())
		return
	}
	if !s.waitLiveHost(r.Context(), hostID, 20*time.Second) {
		output := s.liveProcessError(hostID)
		_ = s.stopLiveProcess(hostID)
		_ = s.store.CloseConversation(r.Context(), conversation.ID)
		status, code, message := liveStartupFailure(provider, output)
		writeErr(w, status, code, message)
		return
	}
	writeJSON(w, http.StatusAccepted, conversation)
}

type conversationPresetSpec struct {
	transport string
	command   string
	args      []string
}

func conversationRuntime(machineID string) string {
	if strings.TrimSpace(machineID) == "" {
		return "local"
	}
	return machineID
}

// waitLiveHost gives the spawned tunnel time to register before a conversation
// is reported as ready.
func (s *Server) waitLiveHost(ctx context.Context, hostID string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if s.live.hasHost(hostID) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(150 * time.Millisecond):
		}
	}
	return s.live.hasHost(hostID)
}

func conversationPreset(provider string) conversationPresetSpec {
	switch {
	case strings.Contains(provider, "codex"):
		return conversationPresetSpec{transport: "auto", command: "codex"}
	case strings.Contains(provider, "claude"):
		return conversationPresetSpec{transport: "auto", command: "claude"}
	case strings.Contains(provider, "dsh"):
		return conversationPresetSpec{transport: "acp", command: "cmd.exe", args: []string{"/c", "dsh", "--profile", "acp"}}
	default:
		return conversationPresetSpec{transport: "acp", command: "cmd.exe", args: []string{"/c", "dsh", "--profile", "acp"}}
	}
}

// getConversation returns the conversation with its transcript.
func (s *Server) getConversation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	conversation, err := s.store.GetConversation(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if conversation == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	messages, err := s.store.ListConversationMessages(r.Context(), id, 200)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conversation, "messages": visibleConversationMessages(messages)})
}

// visibleConversationMessages hides provider-internal command/config dumps that
// older builds persisted as assistant text.
func visibleConversationMessages(messages []*domain.ConversationMessage) []*domain.ConversationMessage {
	visible := make([]*domain.ConversationMessage, 0, len(messages))
	for _, message := range messages {
		text := strings.TrimSpace(message.Text)
		if message.Role == "assistant" &&
			(strings.Contains(text, "<local-command-stdout>") ||
				strings.Contains(text, `"subtype":"local_command"`) ||
				(strings.HasPrefix(text, `{"content":`) && strings.Contains(text, `"type":"system"`))) {
			continue
		}
		visible = append(visible, message)
	}
	return visible
}

// resumeConversation starts a new live host bound to the same backend session.
// A conversation imported without a backend id (for example from a transcript)
// starts a fresh provider session under the same conversation instead of
// failing the reconnect.
func (s *Server) resumeConversation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	conversation, err := s.store.GetConversation(r.Context(), id)
	if err != nil || conversation == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	if existing := s.live.hostForConversation(conversation.ID); existing != "" {
		conversation.HostID = existing
		conversation.Status = "active"
		if err := s.store.UpdateConversation(r.Context(), conversation); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, conversation)
		return
	}
	preset := conversationPreset(conversation.Provider)
	hostID := "live-" + ulid.Make().String()
	conversation.HostID = hostID
	conversation.Status = "active"
	if err := s.store.UpdateConversation(r.Context(), conversation); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.live.bindConversation(hostID, conversation.ID)
	if _, err := s.startLiveHostProcess(liveProcessRequest{
		HostID:         hostID,
		ConversationID: conversation.ID,
		Name:           conversation.Title,
		CWD:            conversation.CWD,
		Transport:      preset.transport,
		Command:        preset.command,
		Args:           preset.args,
		Thread:         conversation.BackendSessionID,
	}); err != nil {
		_ = s.store.SetConversationStatusByHost(r.Context(), hostID, "disconnected")
		writeErr(w, http.StatusInternalServerError, "E_LIVE", err.Error())
		return
	}
	if !s.waitLiveHost(r.Context(), hostID, 20*time.Second) {
		output := s.liveProcessError(hostID)
		_ = s.stopLiveProcess(hostID)
		_ = s.store.SetConversationStatusByHost(r.Context(), hostID, "disconnected")
		status, code, message := liveStartupFailure(conversation.Provider, output)
		writeErr(w, status, code, message)
		return
	}
	writeJSON(w, http.StatusAccepted, conversation)
}

// closeConversation stops the live host and closes the record.
// disconnectConversation stops the live host but keeps the backend session so
// the conversation can be resumed later.
func (s *Server) disconnectConversation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	conversation, err := s.store.GetConversation(r.Context(), id)
	if err != nil || conversation == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	if conversation.HostID != "" {
		_ = s.stopLiveProcess(conversation.HostID)
	}
	if err := s.store.DisconnectConversation(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) closeConversation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	conversation, err := s.store.GetConversation(r.Context(), id)
	if err != nil || conversation == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	if conversation.HostID != "" {
		_ = s.stopLiveProcess(conversation.HostID)
	}
	if r.URL.Query().Get("hard") == "1" {
		if err := s.store.DeleteConversation(r.Context(), id); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.store.CloseConversation(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// persistLiveFrame stores conversation transcripts from the host tunnel.
func (s *Server) persistLiveFrame(hostID string, data []byte) {
	conversationID := s.live.conversationFor(hostID)
	if conversationID == "" {
		return
	}
	var frame struct {
		Type    string         `json:"type"`
		SID     string         `json:"sid"`
		Payload map[string]any `json:"payload"`
	}
	if err := json.Unmarshal(data, &frame); err != nil {
		return
	}
	if strings.TrimSpace(frame.SID) != "" {
		_ = s.store.SetConversationBackendSession(context.Background(), conversationID, strings.TrimSpace(frame.SID))
	}
	role, kind, text := "", "text", ""
	turnID := s.live.turn(hostID)
	clearTurn := false
	switch frame.Type {
	case "keepalive":
		if runtimeSessionID, _ := frame.Payload["runtime_session_id"].(string); strings.TrimSpace(runtimeSessionID) != "" {
			_ = s.store.SetConversationBackendSession(context.Background(), conversationID, runtimeSessionID)
		}
		return
	case "turn-start":
		role = "system"
		kind = "turn-start"
		text = "turn"
		turnID, _ = frame.Payload["turn_id"].(string)
		if strings.TrimSpace(turnID) == "" {
			turnID = "turn-" + ulid.Make().String()
		}
		s.live.setTurn(hostID, turnID)
		_ = s.store.AssignTurnToLatestUserMessage(context.Background(), conversationID, turnID)
	case "turn-end":
		role = "system"
		kind = "turn-end"
		text = "turn"
		clearTurn = true
	case "input":
		text, _ = frame.Payload["data"].(string)
		role = "user"
		if strings.HasPrefix(strings.TrimSpace(text), "/") {
			kind = "command"
		}
	case "text":
		thinking, _ := frame.Payload["thinking"].(bool)
		text, _ = frame.Payload["data"].(string)
		rawText := text
		role = "assistant"
		text = decodeConversationText(text)
		if thinking && (strings.Contains(rawText, `"reasoning"`) || strings.Contains(rawText, `"thinking"`)) {
			kind = "thinking"
		}
		if strings.HasPrefix(strings.TrimSpace(text), "[tool] ") {
			kind = "tool"
			text = strings.TrimPrefix(strings.TrimSpace(text), "[tool] ")
		}
		if kind == "text" && looksLikePlan(text) {
			kind = "plan"
		}
	case "permission-request":
		role = "system"
		kind = "permission"
		text, _ = frame.Payload["summary"].(string)
		if text == "" {
			text, _ = frame.Payload["tool"].(string)
		}
	default:
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	_ = s.store.AppendConversationMessage(context.Background(), &domain.ConversationMessage{
		ID:             "msg-" + ulid.Make().String(),
		ConversationID: conversationID,
		Role:           role,
		Kind:           kind,
		TurnID:         turnID,
		Text:           text,
		CreatedAt:      time.Now().UTC(),
	})
	if clearTurn {
		s.live.setTurn(hostID, "")
	}
}

func decodeConversationText(raw string) string {
	var event struct {
		Type    string `json:"type"`
		Message struct {
			Content any `json:"content"`
		} `json:"message"`
		Content any `json:"content"`
		Delta   struct {
			Text string `json:"text"`
		} `json:"delta"`
	}
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		return raw
	}
	if event.Type == "user" {
		// The user prompt is persisted from the input frame already.
		return ""
	}
	if event.Type == "assistant" {
		return textValue(event.Message.Content)
	}
	if event.Type == "content_block_delta" {
		return event.Delta.Text
	}
	if event.Type == "content_block_start" ||
		event.Type == "content_block_stop" ||
		event.Type == "message_start" ||
		event.Type == "message_stop" ||
		event.Type == "message_delta" {
		return ""
	}
	return raw
}

func looksLikePlan(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "- [ ] ") || strings.HasPrefix(line, "- [x] ") || strings.HasPrefix(line, "- [X] ") {
			return true
		}
	}
	return false
}

func textValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []any:
		var builder strings.Builder
		for _, part := range typed {
			if object, ok := part.(map[string]any); ok {
				if text, ok := object["text"].(string); ok {
					builder.WriteString(text)
				}
			}
		}
		return builder.String()
	default:
		return ""
	}
}
