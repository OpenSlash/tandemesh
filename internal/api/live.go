package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/agent-bridge/protocol"
	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/runtimebroker"
)

// liveHub is the in-memory registry of agent-bridge tunnels. A host keeps one
// outbound tunnel to the plane; mobile/web clients attach through the plane so
// the host can stay behind NAT.
type liveHub struct {
	mu            sync.Mutex
	hosts         map[string]*liveHost
	conversations map[string]string
	turns         map[string]string
	queued        map[string][]string
	dispatching   map[string]bool
	// asks holds each host's unanswered permission requests by request id,
	// so conversation lists can show which sessions wait on a person.
	asks map[string]map[string]liveAsk
}

type liveAsk struct {
	at   time.Time
	data []byte
}

type liveHost struct {
	outcome        string
	finished       time.Time
	queueMu        sync.Mutex
	queueID        string
	id             string
	name           string
	runtime        string
	runtimeSession string
	conversationID string
	// guest opened the conversation; empty for the owner's. ending is set
	// once it is being stopped. The hub's mutex guards both.
	guest  string
	ending bool
	// machineID is the host machine whose agentd started this session.
	machineID   string
	connectedAt time.Time
	lastSeen    time.Time
	tunnel      *liveConn
	clients     map[*liveConn]struct{}
	controller  *liveConn
	// Serialize settings writes with explicit controller changes on this host.
	// Never hold the hub mutex over tunnel I/O.
	settingsMu sync.Mutex
	// models is the session's latest frame naming its models and keepalive
	// its latest state, such as the model in use; clients that attach later
	// get both so their model picker is not empty.
	models    []byte
	keepalive []byte
}

type liveConn struct {
	conn *websocket.Conn
	mu   sync.Mutex
	kind string
}

func newLiveHub() *liveHub {
	return &liveHub{
		hosts:         map[string]*liveHost{},
		conversations: map[string]string{},
		turns:         map[string]string{},
		queued:        map[string][]string{},
		dispatching:   map[string]bool{},
		asks:          map[string]map[string]liveAsk{},
	}
}

func (c *liveConn) write(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writeLocked(data)
}

func (c *liveConn) writeLocked(data []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return c.conn.Write(ctx, websocket.MessageText, data)
}

func (h *liveHub) register(host *liveHost) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if conversationID := h.conversations[host.id]; conversationID != "" {
		host.conversationID = conversationID
	}
	host.lastSeen = time.Now().UTC()
	if previous := h.hosts[host.id]; previous != nil {
		delete(h.asks, host.id)
		host.models, host.keepalive = previous.models, previous.keepalive
		if previous.tunnel != nil {
			_ = previous.tunnel.conn.Close(websocket.StatusNormalClosure, "replaced")
		}
	}
	h.hosts[host.id] = host
}

func (h *liveHub) bindConversation(hostID, conversationID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.conversations[hostID] = conversationID
	if host := h.hosts[hostID]; host != nil {
		host.conversationID = conversationID
	}
}

func (h *liveHub) setTurn(hostID, turnID string) {
	h.mu.Lock()
	if turnID == "" {
		delete(h.turns, hostID)
	} else {
		h.turns[hostID] = turnID
	}
	h.mu.Unlock()
}

// ask records a permission request the host is waiting on.
func (h *liveHub) ask(hostID, requestID string, frame ...[]byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.asks[hostID] == nil {
		h.asks[hostID] = map[string]liveAsk{}
	}
	a := h.asks[hostID][requestID]
	if a.at.IsZero() {
		a.at = time.Now().UTC()
	}
	if len(frame) > 0 {
		a.data = frame[0]
	}
	h.asks[hostID][requestID] = a
}

// answer drops a permission request; an empty id drops them all, as a turn
// that ended leaves nothing to answer.
func (h *liveHub) answer(hostID, requestID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if requestID == "" {
		delete(h.asks, hostID)
		return
	}
	delete(h.asks[hostID], requestID)
	if len(h.asks[hostID]) == 0 {
		delete(h.asks, hostID)
	}
}

// activity says what a connected host is doing: waiting on a permission,
// working on a turn, or nothing ("") when it is idle or not connected.
func (h *liveHub) activity(hostID string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.hosts[hostID] == nil {
		return ""
	}
	if len(h.asks[hostID]) > 0 {
		return domain.ConversationWaiting
	}
	if h.turns[hostID] != "" || h.dispatching[hostID] {
		return domain.ConversationWorking
	}
	return ""
}

func (h *liveHub) turn(hostID string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.turns[hostID]
}

// enqueue stores a client input frame until the host is idle. Queue entries
// are raw wire frames so they can be forwarded to the host unchanged.
func (h *liveHub) enqueue(hostID string, data []byte) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.queued[hostID] = append(h.queued[hostID], string(data))
	return len(h.queued[hostID])
}

func (h *liveHub) queuedCount(hostID string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.queued[hostID])
}

// takeQueued returns the next frame for a host and marks the host as
// dispatching so only one queued turn is in flight at a time.
func (h *liveHub) takeQueued(hostID string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.dispatching[hostID] || h.turns[hostID] != "" || len(h.queued[hostID]) == 0 {
		return "", false
	}
	data := h.queued[hostID][0]
	h.queued[hostID] = h.queued[hostID][1:]
	h.dispatching[hostID] = true
	return data, true
}

func (h *liveHub) markDispatching(hostID string) {
	h.mu.Lock()
	h.dispatching[hostID] = true
	h.mu.Unlock()
}

func (h *liveHub) idle(hostID string) {
	h.mu.Lock()
	delete(h.dispatching, hostID)
	delete(h.turns, hostID)
	h.mu.Unlock()
}

func (h *liveHub) touch(hostID string) {
	h.mu.Lock()
	if host := h.hosts[hostID]; host != nil {
		host.lastSeen = time.Now().UTC()
	}
	h.mu.Unlock()
}

// reap drops hosts that stopped heartbeating and returns their conversation
// bindings so the caller can mark the sessions disconnected.
func (h *liveHub) reap(staleAfter time.Duration) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	cutoff := time.Now().Add(-staleAfter)
	conversations := []string{}
	for id, host := range h.hosts {
		if host.lastSeen.After(cutoff) {
			continue
		}
		if host.conversationID != "" {
			conversations = append(conversations, id)
		}
		if host.tunnel != nil {
			_ = host.tunnel.conn.Close(websocket.StatusGoingAway, "heartbeat timeout")
		}
		delete(h.hosts, id)
		delete(h.asks, id)
	}
	return conversations
}

func (h *liveHub) hasHost(hostID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hosts[hostID] != nil
}

// shutdownHost asks the host to stop its agent process cleanly, releasing the
// provider's writer lock before the plane kills the tunnel as a fallback.
func (h *liveHub) shutdownHost(hostID string, wait time.Duration) bool {
	h.mu.Lock()
	host := h.hosts[hostID]
	var tunnel *liveConn
	if host != nil {
		tunnel = host.tunnel
	}
	h.mu.Unlock()
	if tunnel == nil {
		return false
	}
	frame, _ := json.Marshal(protocol.Message{
		Type:    protocol.TypeControl,
		Payload: map[string]any{"action": "shutdown"},
	})
	_ = tunnel.write(frame)
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if !h.hasHost(hostID) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func (h *liveHub) machineFor(hostID string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if host := h.hosts[hostID]; host != nil {
		return host.machineID
	}
	return ""
}

func (h *liveHub) conversationFor(hostID string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if host := h.hosts[hostID]; host != nil {
		return host.conversationID
	}
	return h.conversations[hostID]
}

// hostForConversation returns an online host already bound to the conversation.
func (h *liveHub) hostForConversation(conversationID string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	for hostID, host := range h.hosts {
		if host.conversationID == conversationID {
			return hostID
		}
	}
	return ""
}

// hostForName returns an online host started for the same conversation title.
func (h *liveHub) hostForName(name string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	for hostID, host := range h.hosts {
		if host.name == name {
			return hostID
		}
	}
	return ""
}

func (h *liveHub) unregister(host *liveHost) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if current := h.hosts[host.id]; current == host {
		delete(h.hosts, host.id)
		delete(h.asks, host.id)
	}
	for client := range host.clients {
		_ = client.conn.Close(websocket.StatusGoingAway, "host disconnected")
	}
}

func (h *liveHub) attach(hostID string, client *liveConn) (*liveHost, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	host := h.hosts[hostID]
	if host == nil || host.tunnel == nil {
		return nil, false
	}
	host.clients[client] = struct{}{}
	if host.controller == nil {
		host.controller = client
	}
	return host, true
}

// A selection admitted before handoff reaches the tunnel first; its agent
// confirmation may arrive later. Changes after handoff must come from the new
// controller. No selection is queued for a future lease.
func (h *liveHub) forwardSetting(host *liveHost, client *liveConn, data []byte, acp bool) (bool, error) {
	host.settingsMu.Lock()
	defer host.settingsMu.Unlock()
	h.mu.Lock()
	allowed := h.hosts[host.id] == host && (host.controller == client || (!acp && host.controller == nil))
	h.mu.Unlock()
	if !allowed {
		return false, nil
	}
	return true, host.tunnel.write(data)
}

func (h *liveHub) changeController(host *liveHost, client *liveConn, release bool) {
	host.settingsMu.Lock()
	defer host.settingsMu.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	if !release {
		host.controller = client
	} else if host.controller == client {
		host.controller = nil
	}
}

func (h *liveHub) detach(host *liveHost, client *liveConn) {
	host.settingsMu.Lock()
	defer host.settingsMu.Unlock()
	h.mu.Lock()
	delete(host.clients, client)
	if host.controller == client {
		host.controller = nil
	}
	h.mu.Unlock()
}

func leaseFrame(controller bool, owner string) []byte {
	data, _ := json.Marshal(map[string]any{
		"type": "control",
		"payload": map[string]any{
			"action":     "lease",
			"controller": controller,
			"owner":      owner,
		},
	})
	return data
}

func errorFrame(code, message string) []byte {
	data, _ := json.Marshal(map[string]any{
		"type": "error",
		"payload": map[string]any{
			"code":    code,
			"message": message,
		},
	})
	return data
}

func queuedFrame(position int) []byte {
	data, _ := json.Marshal(map[string]any{
		"type": "control",
		"payload": map[string]any{
			"action":   "queued",
			"position": position,
		},
	})
	return data
}

func activityFrame(owner string) []byte {
	data, _ := json.Marshal(map[string]any{
		"type": "control",
		"payload": map[string]any{
			"action": "activity",
			"kind":   "typing",
			"owner":  owner,
		},
	})
	return data
}

// broadcastLease tells every attached client whether it currently owns the
// single write lease for this session.
func (h *liveHub) broadcastLease(host *liveHost) {
	h.mu.Lock()
	clients := make([]*liveConn, 0, len(host.clients))
	for client := range host.clients {
		clients = append(clients, client)
	}
	controller := host.controller
	owner := ""
	if controller != nil {
		owner = controller.kind
	}
	h.mu.Unlock()
	for _, client := range clients {
		_ = client.write(leaseFrame(client == controller, owner))
	}
}

func (h *liveHub) list() []*liveHost {
	h.mu.Lock()
	defer h.mu.Unlock()
	items := make([]*liveHost, 0, len(h.hosts))
	for _, host := range h.hosts {
		items = append(items, host)
	}
	return items
}

// Recheck under the viewer's write lock: a clear may already have reached
// this viewer while the request was blocked on an earlier viewer. Never hold
// the hub lock during network I/O.
func (h *liveHub) writeRequest(host *liveHost, client *liveConn, id string, data []byte) error {
	client.mu.Lock()
	defer client.mu.Unlock()
	h.mu.Lock()
	ask, pending := h.asks[host.id][id]
	current := h.hosts[host.id] == host && (host.conversationID == "" || (pending && bytes.Equal(ask.data, data)))
	h.mu.Unlock()
	if !current {
		return nil
	}
	return client.writeLocked(data)
}

func (h *liveHub) broadcast(host *liveHost, data []byte) {
	h.broadcastFrame(host, data, "")
}

func (h *liveHub) broadcastFrame(host *liveHost, data []byte, requestID string) {
	h.mu.Lock()
	clients := make([]*liveConn, 0, len(host.clients))
	for client := range host.clients {
		clients = append(clients, client)
	}
	h.mu.Unlock()
	for _, client := range clients {
		var err error
		if requestID != "" {
			err = h.writeRequest(host, client, requestID, data)
		} else {
			err = client.write(data)
		}
		if err != nil {
			h.detach(host, client)
			_ = client.conn.Close(websocket.StatusNormalClosure, "write failed")
		}
	}
}

func (h *liveHub) broadcastActivity(host *liveHost, from *liveConn) {
	h.mu.Lock()
	clients := make([]*liveConn, 0, len(host.clients))
	for client := range host.clients {
		clients = append(clients, client)
	}
	h.mu.Unlock()
	owner := from.kind
	for _, client := range clients {
		if client == from {
			continue
		}
		_ = client.write(activityFrame(owner))
	}
}

type liveHostInfo struct {
	ID             string    `json:"id"`
	Name           string    `json:"name,omitempty"`
	Runtime        string    `json:"runtime,omitempty"`
	RuntimeSession string    `json:"runtimeSession,omitempty"`
	ConnectedAt    time.Time `json:"connectedAt"`
	Clients        int       `json:"clients"`
	Managed        bool      `json:"managed"`
}

func (s *Server) listLiveHosts(w http.ResponseWriter, _ *http.Request) {
	s.live.mu.Lock()
	items := make([]liveHostInfo, 0, len(s.live.hosts))
	for _, host := range s.live.hosts {
		items = append(items, liveHostInfo{
			ID:             host.id,
			Name:           host.name,
			Runtime:        host.runtime,
			RuntimeSession: host.runtimeSession,
			ConnectedAt:    host.connectedAt,
			Clients:        len(host.clients),
			Managed:        host.machineID != "",
		})
	}
	s.live.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// liveTunnel is the single outbound WebSocket a live session keeps open. The
// session runs under agentd and authenticates as its machine.
func (s *Server) liveTunnel(w http.ResponseWriter, r *http.Request) {
	hostID := r.URL.Query().Get("host_id")
	if hostID == "" {
		http.Error(w, "host_id is required", http.StatusBadRequest)
		return
	}
	machineID, ok := authenticatedMachine(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, "E_MACHINE_TOKEN", "live sessions connect with a machine token")
		return
	}
	if conversationID := strings.TrimSpace(r.URL.Query().Get("conversation_id")); conversationID != "" {
		conversation, err := s.store.GetConversation(r.Context(), conversationID)
		if err != nil || conversation == nil || (conversation.MachineID != "" && conversation.MachineID != machineID) {
			writeErr(w, http.StatusForbidden, "E_MACHINE_SCOPE", "conversation belongs to another machine")
			return
		}
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	conn.SetReadLimit(domain.LiveFrameLimit)
	tunnel := &liveConn{conn: conn}
	host := &liveHost{
		id:             hostID,
		name:           r.URL.Query().Get("name"),
		runtime:        r.URL.Query().Get("runtime"),
		runtimeSession: r.URL.Query().Get("runtime_session"),
		machineID:      machineID,
		connectedAt:    time.Now().UTC(),
		tunnel:         tunnel,
		clients:        map[*liveConn]struct{}{},
	}
	host.queueMu.Lock() // Attach must see either the restored queue or an unbound tunnel.
	s.live.register(host)
	if host.conversationID == "" {
		if conversationID := strings.TrimSpace(r.URL.Query().Get("conversation_id")); conversationID != "" {
			host.conversationID = conversationID
			s.live.bindConversation(host.id, conversationID)
		}
	}
	if host.conversationID == "" {
		if conversation, err := s.store.GetConversationByHostID(context.Background(), host.id); err == nil && conversation != nil {
			host.conversationID = conversation.ID
			s.live.bindConversation(host.id, conversation.ID)
		}
	}
	if host.conversationID == "" && host.runtimeSession != "" {
		if conversation, err := s.store.GetConversationByBackendSession(context.Background(), host.runtimeSession); err == nil && conversation != nil {
			host.conversationID = conversation.ID
			s.live.bindConversation(host.id, conversation.ID)
		}
	}
	if host.conversationID != "" {
		_ = s.store.SetConversationStatusByHost(context.Background(), host.id, "active")
	}
	defer func() {
		s.live.unregister(host)
		if s.live.hasHost(host.id) {
			return
		}
		_ = s.store.SetConversationStatusByHost(context.Background(), host.id, "disconnected")
	}()

	queueErr := s.startDirectQueue(host)
	host.queueMu.Unlock()
	if err := queueErr; err != nil {
		s.log.Warn("restore Direct queue", "error", err)
		return
	}

	for {
		_, data, err := conn.Read(context.Background())
		if err != nil {
			return
		}
		s.live.touch(host.id)
		var peek struct {
			Type    string `json:"type"`
			Payload struct {
				Status    string          `json:"status"`
				Catalog   json.RawMessage `json:"runtime_catalog"`
				RequestID string          `json:"request_id"`
			} `json:"payload"`
		}
		if json.Unmarshal(data, &peek) != nil || peek.Type == "direct-queue" {
			continue
		}
		if peek.Type == "activity" {
			if snapshot := s.directActivity(host.id, data); snapshot != nil {
				s.live.broadcast(host, snapshot)
			}
			continue
		}
		receipt := peek.Type == "turn-start" || peek.Type == "turn-end" || peek.Type == "error"
		// Do not let a new input slip between marking the host idle and
		// applying the end of the previous turn to the durable head.
		if receipt {
			host.queueMu.Lock()
		}
		s.persistLiveFrame(host.id, data)
		switch {
		case peek.Type == "turn-end":
			s.live.mu.Lock()
			host.finished = time.Now().UTC()
			host.outcome = "unknown"
			switch peek.Payload.Status {
			case "success", "completed":
				host.outcome = "completed"
			case "failed", "error":
				host.outcome = "failed"
			}
			s.live.mu.Unlock()
			s.live.idle(host.id)
		case peek.Type == "keepalive":
			s.live.mu.Lock()
			host.keepalive = data
			if len(peek.Payload.Catalog) > 0 {
				host.models = data
			}
			s.live.mu.Unlock()
		}
		if peek.Type == "permission-request" {
			s.live.broadcastFrame(host, data, peek.Payload.RequestID)
		} else {
			s.live.broadcast(host, data)
		}
		if receipt {
			err := s.queueTurn(host, peek.Type, data)
			host.queueMu.Unlock()
			if err != nil {
				s.log.Warn("Direct turn receipt", "error", err)
				return
			}
		}
		s.dispatchQueued(host)
	}
}

// startLive asks the conversation's machine to start its session and waits
// until the session reaches the plane. agentd reports a failed start with the
// agent's output, which liveStartupFailure turns into an answer for the user.
// An isolated session also answers with its folder, even when it failed.
func (s *Server) startLive(ctx context.Context, machineID, provider string, req domain.LiveStart) (folder string, status int, code, message string) {
	machine, err := s.store.GetMachine(ctx, machineID)
	if err != nil {
		return "", http.StatusInternalServerError, "E_DB", err.Error()
	}
	if machine == nil {
		return "", http.StatusBadRequest, "E_MACHINE", "choose the machine to run the conversation on"
	}
	if machine.Status != "online" {
		return "", http.StatusConflict, "E_MACHINE_OFFLINE", machine.Name + " is offline"
	}
	kind, wait := domain.MachineJobLiveStart, 60*time.Second
	if req.Isolation != nil {
		// Its first start may install the sandbox and set the repository up.
		kind, wait = domain.MachineJobLiveStartIsolated, 5*time.Minute
	}
	job, err := s.createMachineJob(ctx, machine.ID, kind, req)
	if err != nil {
		return "", http.StatusInternalServerError, "E_DB", err.Error()
	}
	// agentd may claim the job late, behind an install or a poll retry, then
	// waits up to 40 seconds for the agent; keep room for both.
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if req.Isolation == nil && s.live.hasHost(req.HostID) {
			return "", 0, "", ""
		}
		current, err := s.store.GetMachineJob(ctx, job.ID)
		if err == nil && current != nil && current.Status == "done" && s.live.hasHost(req.HostID) {
			return madeFolder(current.Result), 0, "", ""
		}
		if err == nil && current != nil && current.Status == "failed" {
			if strings.Contains(current.Error, "unknown machine job kind") {
				return madeFolder(current.Result), http.StatusConflict, "E_AGENTD_OUTDATED", "agentd on " + machine.Name + " is too old for live conversations; upgrade it from Machines"
			}
			status, code, message = liveStartupFailure(provider, current.Error)
			return madeFolder(current.Result), status, code, message
		}
		select {
		case <-ctx.Done():
			s.stopLive(context.Background(), machine.ID, req.HostID)
			return "", http.StatusRequestTimeout, "E_LIVE", "request cancelled"
		case <-time.After(300 * time.Millisecond):
		}
	}
	s.stopLive(ctx, machine.ID, req.HostID)
	return "", http.StatusGatewayTimeout, "E_LIVE", "live session on " + machine.Name + " did not reach the plane"
}

// madeFolder is the folder an isolated start prepared, also when the agent
// then failed.
func madeFolder(result json.RawMessage) string {
	var made domain.DirectWorktreeResult
	if json.Unmarshal(result, &made) != nil {
		return ""
	}
	return made.CWD
}

// stopLive ends a session: first cleanly over its tunnel, so the agent
// releases its writer lock, then through its agentd for one that hangs.
func (s *Server) stopLive(ctx context.Context, machineID, hostID string) {
	if m := s.live.machineFor(hostID); m != "" {
		machineID = m
	}
	s.live.shutdownHost(hostID, 3*time.Second)
	if machineID == "" {
		return
	}
	if _, err := s.createMachineJob(ctx, machineID, domain.MachineJobLiveStop, domain.LiveStop{HostID: hostID}); err != nil {
		s.log.Warn("queue live stop", "host", hostID, "error", err)
	}
}

// liveStartupFailure classifies a spawned host failure using the runtime
// capability adapter first, then falls back to output inspection.
func liveStartupFailure(runtimeID, output string) (int, string, string) {
	adapter := runtimebroker.NewRegistry().For(runtimeID)
	owner := adapter.DetectOwner(runtimebroker.Binding{RuntimeID: runtimeID}, output)
	if adapter.Capabilities().ProviderWriterLock && owner.Kind == runtimebroker.OwnerTerminal {
		return http.StatusLocked, "E_LOCKED", "this session is in use by another Codex client; close it there first"
	}
	lower := strings.ToLower(output)
	switch {
	case strings.Contains(lower, "already has an active writer") && adapter.Capabilities().ProviderWriterLock:
		return http.StatusLocked, "E_LOCKED", "this session is in use by another Codex client; close it there first"
	case strings.Contains(lower, "missing environment variable"):
		return http.StatusBadGateway, "E_LIVE", "provider is missing required environment variables: " + tail(output, 400)
	case output != "":
		return http.StatusBadGateway, "E_LIVE", "live host did not connect: " + tail(output, 600)
	default:
		return http.StatusBadGateway, "E_LIVE", "live host did not connect to the plane"
	}
}

func tail(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return value[len(value)-limit:]
}

func (s *Server) stopLiveHost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !s.live.hasHost(id) {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "live host not found")
		return
	}
	s.stopLive(r.Context(), "", id)
	w.WriteHeader(http.StatusNoContent)
}

// dispatchQueued forwards the next queued input when the host is idle.
func (s *Server) dispatchQueued(host *liveHost) {
	data, ok := s.live.takeQueued(host.id)
	if !ok {
		return
	}
	if err := host.tunnel.write([]byte(data)); err != nil {
		s.live.idle(host.id)
	}
}

func (s *Server) attachLiveHost(w http.ResponseWriter, r *http.Request) {
	hostID := chi.URLParam(r, "id")
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	conn.SetReadLimit(domain.LiveFrameLimit)
	client := &liveConn{conn: conn, kind: strings.TrimSpace(r.URL.Query().Get("client"))}
	if client.kind == "" {
		client.kind = "client"
	}
	// Serialize the pending snapshot with broadcasts. A concurrent clear must
	// never overtake a replay and resurrect a resolved request.
	client.mu.Lock()
	host, ok := s.live.attach(hostID, client)
	if !ok {
		client.mu.Unlock()
		_ = conn.Close(websocket.StatusTryAgainLater, "live host is offline")
		return
	}
	defer func() {
		s.live.detach(host, client)
		s.live.broadcastLease(host)
	}()
	s.live.mu.Lock()
	models, keepalive := host.models, host.keepalive
	var pending []liveAsk
	for _, a := range s.live.asks[hostID] {
		if len(a.data) > 0 {
			pending = append(pending, a)
		}
	}
	s.live.mu.Unlock()
	slices.SortFunc(pending, func(a, b liveAsk) int { return a.at.Compare(b.at) })
	for _, ask := range pending {
		if err := client.writeLocked(ask.data); err != nil {
			client.mu.Unlock()
			return
		}
	}
	// Its turn-start went out before this client came. Written under the same
	// lock, so the end of the turn cannot overtake it.
	if s.live.turn(hostID) != "" {
		if err := client.writeLocked([]byte(`{"type":"control","payload":{"action":"turn","active":true}}`)); err != nil {
			client.mu.Unlock()
			return
		}
	}
	client.mu.Unlock()
	s.queueClient(host, client, nil)
	if models != nil {
		_ = client.write(models)
	}
	if keepalive != nil && !bytes.Equal(keepalive, models) {
		_ = client.write(keepalive)
	}
	s.live.broadcastLease(host)

	for {
		_, data, err := conn.Read(context.Background())
		if err != nil {
			return
		}
		var frame struct {
			Type    string         `json:"type"`
			Payload map[string]any `json:"payload"`
		}
		if err := json.Unmarshal(data, &frame); err != nil {
			_ = client.write(errorFrame("E_BRIDGE", "invalid message"))
			continue
		}
		if frame.Type == "direct-queue" || frame.Type == "activity" { // Only the plane and machine produce these snapshots.
			continue
		}
		if frame.Type == "control" {
			action, _ := frame.Payload["action"].(string)
			switch action {
			case "queue":
				s.queueClient(host, client, data)
				continue
			case "take":
				s.live.changeController(host, client, false)
				s.live.broadcastLease(host)
				continue
			case "takeover":
				s.live.changeController(host, client, false)
				s.live.broadcastLease(host)
				// Take the writer and stop the current turn in one step.
				interrupt, _ := json.Marshal(protocol.Message{
					Type:    protocol.TypeControl,
					Payload: map[string]any{"action": protocol.ActionInterrupt},
				})
				if err := host.tunnel.write(interrupt); err != nil {
					return
				}
				continue
			case "release":
				s.live.changeController(host, client, true)
				s.live.broadcastLease(host)
				continue
			case "interrupt":
				s.live.mu.Lock()
				controller := host.controller
				s.live.mu.Unlock()
				if controller != client {
					_ = client.write(errorFrame("E_LEASE", "another client currently controls this session"))
					continue
				}
				if err := host.tunnel.write(data); err != nil {
					return
				}
				continue
			}
			continue
		}

		// Completions for the input box read the session's folder and change
		// nothing, so any client may ask, whoever holds the lease and even
		// during a turn.
		if frame.Type == protocol.TypeListCommands || frame.Type == protocol.TypeListDir {
			if err := host.tunnel.write(data); err != nil {
				return
			}
			continue
		}
		if frame.Type == "permission-response" {
			// A decision is scoped to a single live request. Never enqueue it as
			// input or let a delayed response interrupt an unrelated turn.
			id, _ := frame.Payload["request_id"].(string)
			decision, _ := frame.Payload["decision"].(string)
			s.live.mu.Lock()
			_, open := s.live.asks[hostID][id]
			valid := s.live.hosts[hostID] == host && (decision == "approved" || decision == "denied") && (host.conversationID == "" || open)
			// A viewer answering after the controller left claims the free
			// lease, as any other first write does.
			claimed := valid && host.controller == nil
			if claimed {
				host.controller = client
			}
			allowed := valid && host.controller == client
			if allowed && open {
				delete(s.live.asks[hostID], id)
			}
			s.live.mu.Unlock()
			if claimed {
				s.live.broadcastLease(host)
			}
			if !allowed || id == "" {
				_ = client.write(errorFrame("E_PERMISSION_STALE", "take control and check the pending request"))
				continue
			}
			if err := host.tunnel.write(data); err != nil {
				return
			}
			clear, _ := json.Marshal(protocol.Message{Type: "permission-cleared", Payload: map[string]any{"request_id": id}})
			s.live.broadcast(host, clear)
			continue
		}
		if frame.Type == "permission-cleared" || frame.Type == "permission-request" {
			continue
		}
		if frame.Type == protocol.TypeSessionConfig {
			_, acp := frame.Payload["acp_setting"]
			sent, err := s.live.forwardSetting(host, client, data, acp)
			if err != nil {
				return
			}
			if !sent {
				_ = client.write(errorFrame("E_LEASE", "take control before changing session settings"))
			}
			continue
		}

		s.live.mu.Lock()
		controller := host.controller
		if controller == nil {
			host.controller = client
			controller = client
		}
		s.live.mu.Unlock()
		if frame.Type == "input" {
			if host.queueID != "" {
				// Legacy clients cannot bypass a paused queue or start a
				// competing turn whose receipt would advance the wrong head.
				host.queueMu.Lock()
				pending, err := s.store.DirectQueue(context.Background(), host.queueID)
				if err != nil || len(pending) > 0 || controller != client || s.live.activity(host.id) != "" {
					host.queueMu.Unlock()
					s.queueError(client)
					continue
				}
				s.live.markDispatching(host.id)
				host.queueMu.Unlock()
			}
			s.live.broadcastActivity(host, client)
		}
		if controller != client {
			position := s.live.enqueue(host.id, data)
			_ = client.write(queuedFrame(position))
			s.dispatchQueued(host)
			continue
		}
		s.live.markDispatching(host.id)
		s.persistLiveFrame(host.id, data)
		if err := host.tunnel.write(data); err != nil {
			return
		}
	}
}

// directActivity projects only the typed fields, both on the wire and on disk.
func (s *Server) directActivity(hostID string, data []byte) []byte {
	var frame struct {
		Type    string                `json:"type"`
		Payload domain.DirectActivity `json:"payload"`
	}
	if err := json.Unmarshal(data, &frame); err != nil || frame.Type != "activity" || !frame.Payload.Valid() {
		return nil
	}
	if conversation := s.live.conversationFor(hostID); conversation != "" {
		if err := s.store.SaveDirectActivity(context.Background(), conversation, s.live.turn(hostID), frame.Payload); err != nil {
			s.log.Warn("persist Direct activity", "error", err)
		}
	}
	canonical, err := json.Marshal(frame)
	if err != nil {
		s.log.Warn("encode Direct activity", "error", err)
		return nil
	}
	return canonical
}
