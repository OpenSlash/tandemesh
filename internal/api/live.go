package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/agent-bridge/protocol"
	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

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
}

type liveHost struct {
	id             string
	name           string
	runtime        string
	runtimeSession string
	conversationID string
	connectedAt    time.Time
	lastSeen       time.Time
	tunnel         *liveConn
	clients        map[*liveConn]struct{}
	controller     *liveConn
}

type liveConn struct {
	conn *websocket.Conn
	mu   sync.Mutex
	kind string
}

type liveProcess struct {
	cmd    *exec.Cmd
	output *liveOutput
	done   chan struct{}
}

type liveOutput struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (o *liveOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.Write(p)
}

func (o *liveOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

func newLiveHub() *liveHub {
	return &liveHub{
		hosts:         map[string]*liveHost{},
		conversations: map[string]string{},
		turns:         map[string]string{},
		queued:        map[string][]string{},
		dispatching:   map[string]bool{},
	}
}

func (c *liveConn) write(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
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
	if previous := h.hosts[host.id]; previous != nil && previous.tunnel != nil {
		_ = previous.tunnel.conn.Close(websocket.StatusNormalClosure, "replaced")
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

func (h *liveHub) detach(host *liveHost, client *liveConn) {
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

func (h *liveHub) broadcast(host *liveHost, data []byte) {
	h.mu.Lock()
	clients := make([]*liveConn, 0, len(host.clients))
	for client := range host.clients {
		clients = append(clients, client)
	}
	h.mu.Unlock()
	for _, client := range clients {
		if err := client.write(data); err != nil {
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
		s.liveMu.Lock()
		managed := s.liveProcs[host.id] != nil
		s.liveMu.Unlock()
		items = append(items, liveHostInfo{
			ID:             host.id,
			Name:           host.name,
			Runtime:        host.runtime,
			RuntimeSession: host.runtimeSession,
			ConnectedAt:    host.connectedAt,
			Clients:        len(host.clients),
			Managed:        managed,
		})
	}
	s.live.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// liveTunnel is the single outbound WebSocket kept open by tandemesh-live.
func (s *Server) liveTunnel(w http.ResponseWriter, r *http.Request) {
	hostID := r.URL.Query().Get("host_id")
	if hostID == "" {
		http.Error(w, "host_id is required", http.StatusBadRequest)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	tunnel := &liveConn{conn: conn}
	host := &liveHost{
		id:             hostID,
		name:           r.URL.Query().Get("name"),
		runtime:        r.URL.Query().Get("runtime"),
		runtimeSession: r.URL.Query().Get("runtime_session"),
		connectedAt:    time.Now().UTC(),
		tunnel:         tunnel,
		clients:        map[*liveConn]struct{}{},
	}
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
		_ = s.store.SetConversationStatusByHost(context.Background(), host.id, "disconnected")
	}()

	for {
		_, data, err := conn.Read(context.Background())
		if err != nil {
			return
		}
		s.live.touch(host.id)
		s.persistLiveFrame(host.id, data)
		var peek struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(data, &peek) == nil && peek.Type == "turn-end" {
			s.live.idle(host.id)
		}
		s.dispatchQueued(host)
		s.live.broadcast(host, data)
	}
}

// createLiveHost starts a tandemesh-live tunnel on this machine. The spawned
// host connects back to this plane and appears in /api/v1/live/hosts.
func (s *Server) createLiveHost(w http.ResponseWriter, r *http.Request) {
	var req liveProcessRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	id, err := s.startLiveHostProcess(req)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errLiveRequest) {
			status = http.StatusBadRequest
		}
		writeErr(w, status, "E_LIVE", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"id": id})
}

type liveProcessRequest struct {
	Name           string   `json:"name"`
	CWD            string   `json:"cwd"`
	Transport      string   `json:"transport"`
	Command        string   `json:"command"`
	Args           []string `json:"args"`
	Thread         string   `json:"thread"`
	SandboxMode    string   `json:"sandboxMode"`
	HostID         string   `json:"-"`
	ConversationID string   `json:"-"`
}

var errLiveRequest = errors.New("invalid live request")

func (s *Server) startLiveHostProcess(req liveProcessRequest) (string, error) {
	if strings.TrimSpace(req.Command) == "" {
		return "", fmt.Errorf("%w: command is required", errLiveRequest)
	}
	if req.CWD != "" {
		info, err := os.Stat(req.CWD)
		if err != nil || !info.IsDir() {
			return "", fmt.Errorf("%w: cwd does not exist", errLiveRequest)
		}
	}
	binary, err := liveBinaryPath()
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(req.HostID)
	if id == "" {
		id = "live-" + ulid.Make().String()
	}
	args := []string{
		"-plane", s.livePlaneURL(),
		"-host-id", id,
		"-host-name", strings.TrimSpace(req.Name),
		"-conversation-id", strings.TrimSpace(req.ConversationID),
		"-transport", strings.TrimSpace(req.Transport),
		"-command", strings.TrimSpace(req.Command),
		"-cwd", req.CWD,
	}
	if len(req.Args) > 0 {
		args = append(args, "-args", strings.Join(req.Args, " "))
	}
	if sandbox := strings.TrimSpace(req.SandboxMode); sandbox != "" {
		args = append(args, "-sandbox", sandbox)
	}
	if strings.TrimSpace(req.Thread) != "" {
		args = append(args, "-thread", strings.TrimSpace(req.Thread), "-resume")
	}
	if s.cfg.LocalToken != "" {
		args = append(args, "-token", s.cfg.LocalToken)
	}
	cmd := exec.Command(binary, args...)
	// Managed conversations always start a fresh Codex thread; never adopt a
	// recent thread that an interactive CLI may still own. Merge the user's
	// environment so provider credentials are available to the live host.
	cmd.Env = append(environmentForAgent(), "AGENT_BRIDGE_CODEX_NO_ADOPT=1")
	if sandbox := strings.TrimSpace(req.SandboxMode); sandbox != "" {
		// DSH ACP reads its sandbox policy from the environment during boot.
		cmd.Env = append(cmd.Env, "DSH_PERMISSION_MODE="+sandbox)
	}
	cmd.Dir = req.CWD
	output := &liveOutput{}
	cmd.Stdout = io.MultiWriter(os.Stdout, output)
	cmd.Stderr = io.MultiWriter(os.Stderr, output)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	proc := &liveProcess{cmd: cmd, output: output, done: make(chan struct{})}
	s.liveMu.Lock()
	s.liveProcs[id] = proc
	s.liveMu.Unlock()
	go func() {
		_ = cmd.Wait()
		close(proc.done)
		s.liveMu.Lock()
		delete(s.liveProcs, id)
		s.liveMu.Unlock()
	}()
	return id, nil
}

// liveProcessError returns recent host output so callers can classify startup
// failures such as a provider thread held by another Codex client.
func (s *Server) liveProcessError(id string) string {
	s.liveMu.Lock()
	proc := s.liveProcs[id]
	s.liveMu.Unlock()
	if proc == nil || proc.output == nil {
		return ""
	}
	return strings.TrimSpace(proc.output.String())
}

// liveStartupFailure classifies a spawned host failure using the runtime
// capability adapter first, then falls back to output inspection.
func liveStartupFailure(runtimeID, output string) (int, string, string) {
	adapter := runtimebroker.NewRegistry().For(runtimeID)
	owner := adapter.DetectOwner(runtimebroker.Binding{RuntimeID: runtimeID}, output)
	if adapter.Capabilities().ProviderWriterLock && owner.Kind == runtimebroker.OwnerTerminal {
		return http.StatusLocked, "E_LOCKED", "this session is in use by another Codex client; close it there or take it over"
	}
	lower := strings.ToLower(output)
	switch {
	case strings.Contains(lower, "already has an active writer") && adapter.Capabilities().ProviderWriterLock:
		return http.StatusLocked, "E_LOCKED", "this session is in use by another Codex client; close it there or take it over"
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
	if err := s.stopLiveProcess(id); err != nil {
		writeErr(w, http.StatusConflict, "E_EXTERNAL", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) stopLiveProcess(id string) error {
	s.liveMu.Lock()
	proc := s.liveProcs[id]
	delete(s.liveProcs, id)
	s.liveMu.Unlock()
	if proc == nil || proc.cmd == nil {
		return fmt.Errorf("this live host was not started by the plane")
	}
	cmd := proc.cmd
	// Prefer a graceful agent shutdown so the provider releases its writer.
	shutdown := s.live.shutdownHost(id, 3*time.Second)
	if cmd.Process != nil {
		exited := false
		if shutdown {
			select {
			case <-proc.done:
				exited = true
			case <-time.After(5 * time.Second):
			}
		}
		if !exited {
			killProcessTree(cmd)
			select {
			case <-proc.done:
			case <-time.After(5 * time.Second):
			}
		}
	}
	return nil
}

func (s *Server) livePlaneURL() string {
	listen := strings.TrimSpace(s.cfg.Listen)
	if listen == "" {
		return "http://127.0.0.1:8080"
	}
	_, port, err := net.SplitHostPort(listen)
	if err != nil || port == "" {
		port = "8080"
	}
	return "http://127.0.0.1:" + port
}

func liveBinaryPath() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("TANDEMESH_LIVE_BIN")); configured != "" {
		return configured, nil
	}
	name := "tandemesh-live"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if executable, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(executable), name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	if found, err := exec.LookPath(name); err == nil {
		return found, nil
	}
	return "", fmt.Errorf("tandemesh-live not found; set TANDEMESH_LIVE_BIN")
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
	client := &liveConn{conn: conn, kind: strings.TrimSpace(r.URL.Query().Get("client"))}
	if client.kind == "" {
		client.kind = "client"
	}
	host, ok := s.live.attach(hostID, client)
	if !ok {
		_ = conn.Close(websocket.StatusTryAgainLater, "live host is offline")
		return
	}
	defer func() {
		s.live.detach(host, client)
		s.live.broadcastLease(host)
	}()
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
		if frame.Type == "control" {
			action, _ := frame.Payload["action"].(string)
			switch action {
			case "take":
				s.live.mu.Lock()
				host.controller = client
				s.live.mu.Unlock()
				s.live.broadcastLease(host)
				continue
			case "takeover":
				s.live.mu.Lock()
				host.controller = client
				s.live.mu.Unlock()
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
				s.live.mu.Lock()
				if host.controller == client {
					host.controller = nil
				}
				s.live.mu.Unlock()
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

		s.live.mu.Lock()
		controller := host.controller
		if controller == nil {
			host.controller = client
			controller = client
		}
		s.live.mu.Unlock()
		if frame.Type == "input" {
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
