package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/history"
	"github.com/OpenSlash/tandemesh/internal/runtimebroker"
	"github.com/OpenSlash/tandemesh/internal/scheduler"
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
	if savedTransport(conversation) != "native" {
		writeErr(w, http.StatusBadRequest, "E_TRANSPORT", "native takeover requires a native conversation")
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
	runtime := conversation.Provider
	if savedTransport(conversation) == "acp" {
		runtime = "acp"
	}
	adapter := runtimebroker.NewRegistry().For(runtime)
	owner := adapter.DetectOwner(runtimebroker.Binding{
		ConversationID: conversation.ID,
		RuntimeID:      conversation.Provider,
		BackendSession: conversation.BackendSessionID,
		CWD:            conversation.CWD,
		HostID:         conversation.HostID,
	}, "")
	capabilities := adapter.Capabilities()
	if savedTransport(conversation) == "acp" {
		capabilities.SupportsTakeover = false
		capabilities.SupportsNativePermissions = false
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"capabilities": capabilities,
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
	items, working := []history.TranscriptMessage{}, false
	// The runtime's own id names the transcript file; the bridge session id
	// only does for conversations imported from history.
	sessionID, err := s.store.ConversationRuntimeSession(r.Context(), conversation.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if sessionID == "" {
		sessionID = conversation.BackendSessionID
	}
	if savedTransport(conversation) == "native" && sessionID != "" {
		home, homeErr := os.UserHomeDir()
		if homeErr == nil {
			scanned, scanErr := history.TranscriptForSession(home, conversation.Provider, sessionID, 200)
			if scanErr != nil {
				writeErr(w, http.StatusInternalServerError, "E_TRANSCRIPT", scanErr.Error())
				return
			}
			// A missing session file yields nil, which clients would read as null.
			if scanned != nil {
				items = scanned
			}
			working = strings.EqualFold(conversation.Provider, "codex") && history.CodexWorking(home, sessionID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "readOnly": true, "working": working})
}

// listConversations returns conversations across agents.
func (s *Server) listConversations(w http.ResponseWriter, r *http.Request) {
	s.writeConversations(w, r, "")
}

// listAgentConversations returns persistent conversations for one agent.
func (s *Server) listAgentConversations(w http.ResponseWriter, r *http.Request) {
	s.writeConversations(w, r, chi.URLParam(r, "id"))
}

// writeConversations lists conversations, of one agent when agentID is
// set, in the requested workspace or every accessible one.
func (s *Server) writeConversations(w http.ResponseWriter, r *http.Request, agentID string) {
	workspaceID := strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	if workspaceID == "" {
		workspaceID = "all"
	}
	scope, ok := s.scopeOf(w, r, workspaceID)
	if !ok {
		return
	}
	items, next, err := s.store.ListConversations(r.Context(), scope, agentID, pageOf(r))
	if err != nil {
		writeListErr(w, err)
		return
	}
	names := guestNames{store: s.store}
	for _, item := range items {
		s.describeLive(item)
		if guest := domain.GuestIDOf(item.CreatedBy); guest != "" {
			item.GuestName = names.of(r.Context(), item.WorkspaceID, guest)
		}
	}
	writePage(w, "items", items, next)
}

type createConversationRequest struct {
	worktree         bool   // Only the dedicated route opts in; older planes must not ignore it.
	Transport        string `json:"transport"`
	WorkspaceID      string `json:"workspaceId"`
	MachineID        string `json:"machineId"`
	RuntimeID        string `json:"runtimeId"`
	Title            string `json:"title"`
	Provider         string `json:"provider"`
	CWD              string `json:"cwd"`
	BackendSessionID string `json:"backendSessionId"`
	SandboxMode      string `json:"sandboxMode"`
	// Isolated runs the agent in the sandbox. In a Git folder it also gets a
	// worktree of its own.
	Isolated bool `json:"isolated"`
}

// createAgentConversation opens a direct conversation on an agent's runtime
// and machine.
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
	if req.RuntimeID == "" && req.Provider == "" {
		req.RuntimeID = agent.Backend
	}
	if agent.MachineID != "" {
		if req.MachineID != "" && req.MachineID != agent.MachineID {
			writeErr(w, http.StatusBadRequest, "E_RUNTIME", "agent does not belong to the selected host")
			return
		}
		req.MachineID = agent.MachineID
	}
	if req.Title == "" {
		req.Title = agent.Name + " chat"
	}
	s.openConversation(w, r, agentID, req)
}

// createConversation opens a direct conversation with a runtime on a
// machine; no agent is involved.
func (s *Server) createConversation(w http.ResponseWriter, r *http.Request) {
	s.createDirect(w, r, false)
}

func (s *Server) createWorktreeConversation(w http.ResponseWriter, r *http.Request) {
	s.createDirect(w, r, true)
}

func (s *Server) createDirect(w http.ResponseWriter, r *http.Request, worktree bool) {
	var req createConversationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if strings.TrimSpace(req.RuntimeID) == "" {
		writeErr(w, http.StatusBadRequest, "E_RUNTIME", "runtimeId is required")
		return
	}
	if worktree && (strings.TrimSpace(req.CWD) == "" || req.BackendSessionID != "") {
		writeErr(w, http.StatusBadRequest, "E_WORKTREE", "choose a Git folder for a new conversation, not a history session")
		return
	}
	req.worktree = worktree
	s.openConversation(w, r, "", req)
}

// openConversation records a conversation and starts its session on the
// machine. A session that cannot start leaves the record closed.
func (s *Server) openConversation(w http.ResponseWriter, r *http.Request, agentID string, req createConversationRequest) {
	provider := strings.ToLower(strings.TrimSpace(req.RuntimeID))
	if provider == "" {
		provider = strings.ToLower(strings.TrimSpace(req.Provider))
	}
	machineID := strings.TrimSpace(req.MachineID)
	if machineID == "" {
		writeErr(w, http.StatusBadRequest, "E_MACHINE", "choose the machine to run the conversation on")
		return
	}
	if provider == "dsh" {
		provider = "deepseek"
	}
	machine, err := s.store.GetMachine(r.Context(), machineID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if machine == nil {
		writeErr(w, http.StatusBadRequest, "E_MACHINE", "machine not found")
		return
	}
	if machine.Status != "online" {
		writeErr(w, http.StatusConflict, "E_MACHINE_OFFLINE", machine.Name+" is offline")
		return
	}
	if req.Isolated {
		if strings.TrimSpace(req.CWD) == "" || req.BackendSessionID != "" || req.SandboxMode != "" {
			writeErr(w, http.StatusBadRequest, "E_ISOLATION", "an isolated conversation needs a folder, and cannot continue a history session or set a sandbox mode")
			return
		}
		if why := scheduler.WhyNotIsolated(machine, provider, false); why != "" {
			writeErr(w, http.StatusConflict, "E_ISOLATION", machine.Name+" cannot isolate this agent: "+why)
			return
		}
		// Only the adapter's agent can start inside the sandbox.
		if req.Transport == "" || req.Transport == "auto" {
			req.Transport = "acp"
		}
	}
	transport := resolveTransport(machine, provider, req.Transport, req.BackendSessionID != "")
	// A native sandbox is not interchangeable with an adapter's permission
	// policy. Never silently drop it, including on an Auto fallback.
	if transport == "acp" && hasNativeBridge(provider) && req.SandboxMode != "" {
		writeErr(w, http.StatusBadRequest, "E_TRANSPORT", "sandboxMode requires the native transport for this runtime")
		return
	}
	if transport == "" || (req.Isolated && transport != "acp") {
		writeErr(w, http.StatusBadRequest, "E_TRANSPORT", "requested conversation transport is not available for this runtime on this machine")
		return
	}
	if req.worktree && !req.Isolated {
		if cwd, ok := s.prepareDirectWorktree(w, r, machineID, req.CWD); ok {
			req.CWD = cwd
		} else {
			return
		}
	}
	if req.Title == "" {
		req.Title = provider + " chat"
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
		Transport:        transport,
		BackendSessionID: req.BackendSessionID,
		HostID:           hostID,
		CWD:              req.CWD,
		Status:           "active",
		Isolated:         req.Isolated,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.store.CreateConversation(r.Context(), conversation); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	// Bind before starting: the live host sends its first keepalive immediately.
	s.live.bindConversation(hostID, conversation.ID)
	start := conversationStart(conversation)
	start.SandboxMode, start.Fresh = req.SandboxMode, req.Isolated
	if status, code, message := s.startConversation(r.Context(), conversation, start); status != 0 {
		_ = s.store.CloseConversation(r.Context(), conversation.ID)
		writeErr(w, status, code, message)
		return
	}
	writeJSON(w, http.StatusAccepted, conversation)
}

// startConversation starts a conversation's session, inside the sandbox when
// it is isolated, and notes the folder its machine chose.
func (s *Server) startConversation(ctx context.Context, c *domain.Conversation, start domain.LiveStart) (int, string, string) {
	guest := domain.GuestIDOf(c.CreatedBy)
	if c.Isolated || guest != "" {
		ws, err := s.store.GetWorkspace(ctx, c.WorkspaceID)
		if err != nil {
			return http.StatusInternalServerError, "E_DB", err.Error()
		}
		start.Isolation = &domain.Isolation{Domains: []string{}}
		if ws != nil && ws.Isolation != nil {
			start.Isolation.Domains = ws.Isolation.Domains
		}
		if guest != "" {
			if start.Isolation, err = scheduler.GuestIsolation(ctx, s.store, ws, guest); err != nil {
				return http.StatusInternalServerError, "E_DB", err.Error()
			}
			// One that began in the sandbox has its memory there.
			start.Isolation.Open = start.Isolation.Open && !c.Isolated
		}
	}
	folder, status, code, message := s.startLive(ctx, c.MachineID, c.Provider, start)
	if folder == "" || folder == c.CWD {
		return status, code, message
	}
	// Also after a failed start: resuming must not go on in the user's own
	// checkout.
	c.CWD = folder
	if err := s.store.SetConversationFolder(ctx, c.ID, folder); err != nil {
		s.stopLive(ctx, c.MachineID, c.HostID)
		return http.StatusInternalServerError, "E_DB", err.Error()
	}
	return status, code, message
}

func (s *Server) prepareDirectWorktree(w http.ResponseWriter, r *http.Request, machineID, dir string) (string, bool) {
	ctx := r.Context()
	job, err := s.createMachineJob(ctx, machineID, domain.MachineJobDirectWorktree, domain.DirectWorktreeRequest{CWD: dir, Deadline: time.Now().Add(30 * time.Second)})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not request a worktree")
		return "", false
	}
	done, err := s.awaitMachineJob(ctx, job.ID, 32*time.Second)
	if err != nil {
		writeErr(w, http.StatusGatewayTimeout, "E_WORKTREE", "worktree not confirmed; check git worktree list before retrying")
		return "", false
	}
	if done.Status == "failed" && strings.Contains(done.Error, "unknown machine job kind") {
		writeErr(w, http.StatusConflict, "E_AGENTD_OUTDATED", "upgrade agentd to create a worktree")
		return "", false
	}
	var result domain.DirectWorktreeResult
	if done.Status != "done" || json.Unmarshal(done.Result, &result) != nil || strings.TrimSpace(result.CWD) == "" || result.CWD == dir {
		writeErr(w, http.StatusBadGateway, "E_WORKTREE", "could not prepare a separate worktree; check the committed folder, sibling permissions and git worktree list")
		return "", false
	}
	return result.CWD, true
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
	s.describeLive(conversation)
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
	conversation.Transport = savedTransport(conversation)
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
	if status, code, message := s.reconnect(r.Context(), conversation); status != 0 {
		writeErr(w, status, code, message)
		return
	}
	writeJSON(w, http.StatusAccepted, conversation)
}

// reconnect starts a stopped conversation's agent again, on the session it
// had.
func (s *Server) reconnect(ctx context.Context, conversation *domain.Conversation) (int, string, string) {
	if conversation.Transport == "native" || s.loadsSessions(ctx, conversation) {
		// The bridge resumes the agent's own thread. A conversation started
		// here first stored the bridge's session id, which Codex does not
		// know, so it opened a new thread and lost the context.
		runtimeSessionID, err := s.store.ConversationRuntimeSession(ctx, conversation.ID)
		if err != nil {
			return http.StatusInternalServerError, "E_DB", err.Error()
		}
		if runtimeSessionID != "" {
			conversation.BackendSessionID = runtimeSessionID
		}
	}
	hostID := "live-" + ulid.Make().String()
	conversation.HostID = hostID
	conversation.Status = "active"
	if err := s.store.UpdateConversation(ctx, conversation); err != nil {
		return http.StatusInternalServerError, "E_DB", err.Error()
	}
	s.live.bindConversation(hostID, conversation.ID)
	status, code, message := s.startConversation(ctx, conversation, conversationStart(conversation))
	if status != 0 {
		_ = s.store.SetConversationStatusByHost(ctx, hostID, "disconnected")
	}
	return status, code, message
}

// loadsSessions reports whether a conversation's agent said it can go on with
// an earlier session. Another would fail to start when asked to.
func (s *Server) loadsSessions(ctx context.Context, c *domain.Conversation) bool {
	m, err := s.store.GetMachine(ctx, c.MachineID)
	if err != nil || m == nil {
		return false // starting it reports either
	}
	for _, r := range m.RuntimeDetails {
		if r.ID == c.Provider {
			return r.LoadSession != nil && *r.LoadSession
		}
	}
	return false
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
		s.stopLive(r.Context(), conversation.MachineID, conversation.HostID)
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
		s.stopLive(r.Context(), conversation.MachineID, conversation.HostID)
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

// describeLive fills in whether a conversation's session is connected and
// what it is doing, from the tunnels this plane holds.
func (s *Server) describeLive(c *domain.Conversation) {
	c.Transport = savedTransport(c)
	if c.HostID == "" || c.Status != "active" {
		return
	}
	c.Online = s.live.hasHost(c.HostID)
	c.Activity = s.live.activity(c.HostID)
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
	clearTurn, piece := false, false
	switch frame.Type {
	case "keepalive":
		// Kept apart from backend_session_id, which every frame's sid rewrites
		// and resume relies on.
		if runtimeSessionID, _ := frame.Payload["runtime_session_id"].(string); strings.TrimSpace(runtimeSessionID) != "" {
			_ = s.store.SetConversationRuntimeSession(context.Background(), conversationID, strings.TrimSpace(runtimeSessionID))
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
		s.live.answer(hostID, "")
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
		if said := typedElsewhere(text); said != "" {
			// The agent repeats every prompt; only one typed in another
			// client, such as the terminal, is news.
			if s.alreadySaid(conversationID, said) {
				return
			}
			s.saveUserText(conversationID, turnID, said)
			return
		}
		text = decodeConversationText(text)
		// A plain piece of a streamed reply may be only a space or a line
		// break, which belongs to it.
		piece = text == rawText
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
	case "error":
		// A turn that failed says why in the transcript, not only on the
		// screen of whoever was watching.
		role = "system"
		kind = "error"
		text, _ = frame.Payload["message"].(string)
	case "permission-cleared", "permission-response":
		if requestID, _ := frame.Payload["request_id"].(string); requestID != "" {
			s.live.answer(hostID, requestID)
		}
		return
	case "permission-request":
		if requestID, _ := frame.Payload["request_id"].(string); requestID != "" {
			s.live.ask(hostID, requestID, data)
		}
		role = "system"
		kind = "permission"
		text, _ = frame.Payload["summary"].(string)
		if text == "" {
			text, _ = frame.Payload["tool"].(string)
		}
	default:
		return
	}
	if text == "" || (!piece && strings.TrimSpace(text) == "") {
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

// typedElsewhere returns the prompt a Codex user event carries. Claude sends
// tool results and its own notes as user events, without a source id.
func typedElsewhere(raw string) string {
	var event struct {
		Type     string `json:"type"`
		SourceID string `json:"source_id"`
		Message  struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal([]byte(raw), &event) != nil || event.Type != "user" || event.SourceID == "" {
		return ""
	}
	var text string
	if json.Unmarshal(event.Message.Content, &text) == nil {
		return strings.TrimSpace(text)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(event.Message.Content, &parts)
	for _, part := range parts {
		if part.Type == "text" {
			text += part.Text
		}
	}
	return strings.TrimSpace(text)
}

// alreadySaid reports whether text is the prompt that opened this turn.
func (s *Server) alreadySaid(conversationID, text string) bool {
	last, err := s.store.ListConversationMessages(context.Background(), conversationID, 5)
	if err != nil {
		return true // a prompt missing from history beats one shown twice
	}
	for _, message := range slices.Backward(last) {
		if message.Kind == "turn-start" {
			continue
		}
		return message.Role == "user" && strings.TrimSpace(message.Text) == text
	}
	return false
}

func (s *Server) saveUserText(conversationID, turnID, text string) {
	kind := "text"
	if strings.HasPrefix(text, "/") {
		kind = "command"
	}
	if err := s.store.AppendConversationMessage(context.Background(), &domain.ConversationMessage{
		ID:             "msg-" + ulid.Make().String(),
		ConversationID: conversationID,
		Role:           "user",
		Kind:           kind,
		TurnID:         turnID,
		Text:           text,
		CreatedAt:      time.Now().UTC(),
	}); err != nil {
		s.log.Warn("persist prompt from another client", "error", err)
	}
}

func decodeConversationText(raw string) string {
	var event struct {
		Type    string `json:"type"`
		Message struct {
			Content any `json:"content"`
		} `json:"message"`
		Content any    `json:"content"`
		Text    string `json:"text"`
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
	switch event.Type {
	case "":
		// Plain text that happens to be a JSON object, e.g. an ACP reply.
		return raw
	case "system":
		if text := textValue(event.Content); text != "" {
			return text
		}
		return textValue(event.Message.Content)
	case "reasoning", "thinking":
		for _, text := range []string{event.Delta.Text, textValue(event.Content), event.Text} {
			if text != "" {
				return text
			}
		}
		return ""
	}
	// Other stream-json events (init, hooks, rate limits, results) are
	// bookkeeping. The live clients drop them, so history must too.
	return ""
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
