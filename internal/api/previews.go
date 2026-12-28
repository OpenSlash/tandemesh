package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// A preview shows a dev server that listens on a machine's own loopback
// address. The plane serves it on a port of its own, so that the page is
// another origin than the control panel, and reaches the machine through
// sockets the machine opened: neither the dev server nor the machine has to
// be reachable.
//
// What a preview serves is code nobody reviewed. It gets no credential of
// the plane, and the plane refuses requests its pages make.

const (
	previewTicketTTL = time.Minute
	previewIdle      = 30 * time.Minute
	maxPreviews      = 20
	// previewTicketParam carries the one-time ticket that opens a preview.
	previewTicketParam = "tandemesh_preview"
	// planeCookies start with this; a dev server never sees or sets them.
	planeCookies = "tandemesh_"
)

type previewHub struct {
	mu   sync.Mutex
	open map[string]*preview
	// ports are the ports previews were ever served on: a page stays on
	// screen after its preview has closed.
	ports map[string]bool
	idle  time.Duration
}

func newPreviewHub() *previewHub {
	return &previewHub{open: map[string]*preview{}, ports: map[string]bool{}, idle: previewIdle}
}

type preview struct {
	id, workspaceID, machineID string
	port                       int // on the machine
	listenPort                 int
	secret                     string
	conns                      chan *previewConn
	srv                        *http.Server
	done                       chan struct{}

	mu      sync.Mutex
	tickets map[string]time.Time
	active  int
	used    time.Time
}

// previewConn is a socket the machine opened ahead of its use.
type previewConn struct {
	ws   *websocket.Conn
	done chan struct{}
	once sync.Once
}

func (c *previewConn) close() {
	c.once.Do(func() {
		_ = c.ws.CloseNow()
		close(c.done)
	})
}

// previewStream is a used previewConn, closed along with it.
type previewStream struct {
	net.Conn
	conn *previewConn
}

func (s previewStream) Close() error {
	err := s.Conn.Close()
	s.conn.close()
	return err
}

func randomSecret() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b) // never fails; it ends the program instead
	return hex.EncodeToString(b)
}

// get returns an open preview.
func (h *previewHub) get(id string) *preview {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.open[id]
}

// close ends a preview; the machine learns of it when its next socket is
// refused.
func (h *previewHub) close(id string) {
	h.mu.Lock()
	p := h.open[id]
	delete(h.open, id)
	h.mu.Unlock()
	if p != nil {
		close(p.done)
		_ = p.srv.Close() // ends its listeners too
	}
}

func (h *previewHub) closeIdle(now time.Time) {
	h.mu.Lock()
	var idle []string
	for id, p := range h.open {
		p.mu.Lock()
		if p.active == 0 && now.Sub(p.used) > h.idle {
			idle = append(idle, id)
		}
		p.mu.Unlock()
	}
	h.mu.Unlock()
	for _, id := range idle {
		h.close(id)
	}
}

func (h *previewHub) servedOn(port string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ports[port]
}

// refusePreviewPages turns away requests made by a previewed page. A port
// makes another origin but not another site, so the browser sends the
// panel's cookies along, and a socket or a simple POST needs no permission.
func (s *Server) refusePreviewPages(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && origin != "null" {
			if u, err := url.Parse(origin); err == nil && u.Port() != "" && s.previews.servedOn(u.Port()) {
				writeErr(w, http.StatusForbidden, "E_ORIGIN", "a previewed page may not use the plane")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// previewSource is what a preview is opened from: a conversation, a terminal
// or an agent session, by the machine and folder it works in.
type previewSource struct{ workspaceID, machineID, cwd string }

func (s *Server) previewSource(w http.ResponseWriter, r *http.Request, kind string) (previewSource, bool) {
	ctx, id := r.Context(), chi.URLParam(r, "id")
	var src previewSource
	var err error
	found := false
	switch kind {
	case "conversation":
		var c *domain.Conversation
		if c, err = s.store.GetConversation(ctx, id); err == nil && c != nil {
			src, found = previewSource{c.WorkspaceID, c.MachineID, c.CWD}, true
		}
	case "terminal":
		var t *domain.TerminalSession
		if t, err = s.store.GetTerminalSession(ctx, id); err == nil && t != nil {
			src, found = previewSource{t.WorkspaceID, t.MachineID, t.Cwd}, true
		}
	case "session":
		src, found, err = s.sessionPreviewSource(ctx, id)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return src, false
	}
	if !found {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", kind+" not found")
		return src, false
	}
	if !s.requireWorkspace(w, r, src.workspaceID) {
		return src, false
	}
	var machine *domain.Machine
	if src.machineID != "" {
		if machine, err = s.store.GetMachine(ctx, src.machineID); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return src, false
		}
	}
	if machine == nil || machine.Status != "online" {
		writeErr(w, http.StatusConflict, "E_MACHINE_OFFLINE", "the machine is not online")
		return src, false
	}
	if slices.Contains(machine.Labels, TerminalOffLabel) {
		// Its owner refuses remote shells; what listens there only for that
		// machine is as private.
		writeErr(w, http.StatusForbidden, "E_TERMINAL_OFF", "remote terminals disabled")
		return src, false
	}
	return src, true
}

func (s *Server) sessionPreviewSource(ctx context.Context, id string) (previewSource, bool, error) {
	sess, err := s.store.GetAgentSession(ctx, id)
	if err != nil || sess == nil {
		return previewSource{}, false, err
	}
	src := previewSource{workspaceID: sess.WorkspaceID}
	if sess.LastRunID != "" {
		run, err := s.store.GetRun(ctx, sess.LastRunID)
		if err != nil {
			return src, true, err
		}
		if run != nil {
			src.machineID, src.cwd = run.MachineID, run.WorktreePath
		}
	}
	if sess.WorktreeID != "" {
		wt, err := s.store.GetWorktree(ctx, sess.WorktreeID)
		if err != nil {
			return src, true, err
		}
		if wt != nil {
			src.cwd = wt.Path
		}
	}
	return src, true, nil
}

func (s *Server) listPorts(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		src, ok := s.previewSource(w, r, kind)
		if !ok {
			return
		}
		result, ok := s.askMachine(w, r, src.machineID, domain.MachineJobListPorts, domain.ListPortsRequest{CWD: src.cwd}, "upgrade agentd to preview", "E_PORTS")
		if ok {
			writeJSON(w, http.StatusOK, result)
		}
	}
}

// previewOpened tells a client where to open a preview: ListenPort on the
// host it reaches the plane at, with Path, which works once.
type previewOpened struct {
	ID         string `json:"id"`
	Port       int    `json:"port"`
	ListenPort int    `json:"listenPort"`
	Path       string `json:"path"`
}

func (s *Server) openPreview(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var body struct {
			Port int    `json:"port"`
			Path string `json:"path"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "E_BODY", "invalid JSON")
			return
		}
		if body.Port < 1 || body.Port > 65535 {
			writeErr(w, http.StatusBadRequest, "E_PORT", "port must be between 1 and 65535")
			return
		}
		target, err := url.Parse(body.Path)
		if err != nil || target.Host != "" || target.Scheme != "" || target.Opaque != "" {
			writeErr(w, http.StatusBadRequest, "E_PATH", "path must be a path on the server")
			return
		}
		src, ok := s.previewSource(w, r, kind)
		if !ok {
			return
		}
		p, err := s.previewFor(src, body.Port)
		if errors.Is(err, errTooManyPreviews) {
			writeErr(w, http.StatusTooManyRequests, "E_BUSY", err.Error())
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_PREVIEW", err.Error())
			return
		}
		// Asked every time: the machine may have restarted since.
		if _, ok := s.askMachine(w, r, src.machineID, domain.MachineJobPreviewOpen, domain.PreviewOpenRequest{ID: p.id, Port: p.port}, "upgrade agentd to preview", "E_PREVIEW_PORT"); !ok {
			return
		}
		query := target.Query()
		query.Set(previewTicketParam, p.ticket(time.Now()))
		writeJSON(w, http.StatusCreated, previewOpened{ID: p.id, Port: p.port, ListenPort: p.listenPort,
			Path: "/" + strings.TrimLeft(target.EscapedPath(), "/") + "?" + query.Encode()})
	}
}

func (s *Server) closePreview(w http.ResponseWriter, r *http.Request) {
	p := s.previews.get(chi.URLParam(r, "id"))
	if p == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "preview not found")
		return
	}
	if !s.requireWorkspace(w, r, p.workspaceID) {
		return
	}
	s.previews.close(p.id)
	w.WriteHeader(http.StatusNoContent)
}

var errTooManyPreviews = errors.New("too many previews are open; close one first")

// previewFor returns the open preview of a machine's port, or serves a new
// one next to every address the plane listens on.
func (s *Server) previewFor(src previewSource, port int) (*preview, error) {
	h := s.previews
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.open {
		if p.workspaceID == src.workspaceID && p.machineID == src.machineID && p.port == port {
			p.touch()
			return p, nil
		}
	}
	if len(h.open) >= maxPreviews {
		return nil, errTooManyPreviews
	}
	host, _, err := net.SplitHostPort(s.cfg.Listen)
	if err != nil {
		host = "127.0.0.1"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return nil, fmt.Errorf("listen for the preview: %w", err)
	}
	p := &preview{
		id: "prv_" + ulid.Make().String(), workspaceID: src.workspaceID, machineID: src.machineID, port: port,
		listenPort: ln.Addr().(*net.TCPAddr).Port, secret: randomSecret(),
		conns: make(chan *previewConn, 16), done: make(chan struct{}), tickets: map[string]time.Time{}, used: time.Now(),
	}
	p.srv = &http.Server{Handler: p.handler(), ReadHeaderTimeout: 5 * time.Second}
	serve := func(ln net.Listener) {
		if err := p.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.log.Warn("serve preview", "preview", p.id, "err", err)
		}
	}
	go serve(ln)
	// Best effort: without it the preview still works on the other addresses.
	if node := s.tailnet.Load(); node != nil {
		// Aside: with TLS it waits until the node is signed in.
		go func() {
			ln, err := node.Listen(p.listenPort)
			if err != nil {
				s.log.Warn("preview on tailscale", "err", err)
				return
			}
			serve(ln)
		}()
	}
	h.open[p.id] = p
	h.ports[strconv.Itoa(p.listenPort)] = true
	return p, nil
}

func (p *preview) touch() {
	p.mu.Lock()
	p.used = time.Now()
	p.mu.Unlock()
}

func (p *preview) ticket(now time.Time) string {
	ticket := randomSecret()
	p.mu.Lock()
	defer p.mu.Unlock()
	for old, until := range p.tickets {
		if now.After(until) {
			delete(p.tickets, old)
		}
	}
	p.tickets[ticket] = now.Add(previewTicketTTL)
	return ticket
}

func (p *preview) redeem(ticket string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	until, ok := p.tickets[ticket]
	delete(p.tickets, ticket)
	return ok && now.Before(until)
}

// cookieName is per preview: cookies are shared by all ports of a host.
func (p *preview) cookieName() string { return planeCookies + p.id }

func (p *preview) handler() http.Handler {
	proxy := p.proxy()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if query := r.URL.Query(); query.Has(previewTicketParam) {
			if !p.redeem(query.Get(previewTicketParam), time.Now()) && !p.admitted(r) {
				previewPage(w, http.StatusForbidden, "This preview link was used or has expired. Open the preview again from Tandemesh.")
				return
			}
			http.SetCookie(w, &http.Cookie{Name: p.cookieName(), Value: p.secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
			query.Del(previewTicketParam)
			// One slash: two would name another host.
			target := "/" + strings.TrimLeft(r.URL.EscapedPath(), "/")
			if rest := query.Encode(); rest != "" {
				target += "?" + rest
			}
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Location", target)
			w.WriteHeader(http.StatusFound)
			return
		}
		if !p.admitted(r) {
			previewPage(w, http.StatusForbidden, "Open this preview from Tandemesh.")
			return
		}
		if r.URL.Path == previewPickPath {
			servePreviewPick(w)
			return
		}
		p.mu.Lock()
		p.active++
		p.mu.Unlock()
		defer func() {
			p.mu.Lock()
			p.active--
			p.used = time.Now()
			p.mu.Unlock()
		}()
		proxy.ServeHTTP(w, r)
	})
}

func (p *preview) admitted(r *http.Request) bool {
	cookie, err := r.Cookie(p.cookieName())
	return err == nil && constantTimeEqual(cookie.Value, p.secret)
}

func previewPage(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html><meta name="viewport" content="width=device-width"><title>Preview</title><body style="font:15px system-ui;padding:2rem;color:#555;background:#fff">%s`, html.EscapeString(text)) // the reader may be gone
}

func (p *preview) proxy() http.Handler {
	local := "localhost:" + strconv.Itoa(p.port)
	return &httputil.ReverseProxy{
		FlushInterval: -1,
		Transport: &http.Transport{
			DialContext:         func(ctx context.Context, _, _ string) (net.Conn, error) { return p.dial(ctx) },
			MaxIdleConnsPerHost: 32,
			IdleConnTimeout:     time.Minute,
			DisableCompression:  true,
		},
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out = pr.Out.WithContext(context.WithValue(pr.Out.Context(), previewHostKey{}, pr.In.Host))
			out := pr.Out
			// Dev servers answer only to the name they were started for, and
			// take sockets only from their own pages.
			for _, name := range []string{"Origin", "Referer"} {
				if u, err := url.Parse(out.Header.Get(name)); err == nil && u.Host != "" && u.Host == pr.In.Host {
					u.Scheme, u.Host = "http", local
					out.Header.Set(name, u.String())
				}
			}
			out.URL.Scheme, out.URL.Host, out.Host = "http", local, local
			// The script that picks elements is added to pages, which must
			// be readable for that.
			if strings.Contains(out.Header.Get("Accept"), "text/html") {
				out.Header.Del("Accept-Encoding")
			}
			cookies := out.Cookies()
			out.Header.Del("Cookie")
			for _, c := range cookies {
				if !strings.HasPrefix(c.Name, planeCookies) {
					out.AddCookie(c)
				}
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			h := resp.Header
			if u, err := url.Parse(h.Get("Location")); err == nil && isLoopbackHost(u.Hostname()) && u.Port() == strconv.Itoa(p.port) {
				h.Set("Location", (&url.URL{Path: "/" + strings.TrimLeft(u.Path, "/"), RawQuery: u.RawQuery, Fragment: u.Fragment}).String())
			}
			set := h.Values("Set-Cookie")
			h.Del("Set-Cookie")
			for _, line := range set {
				if !strings.HasPrefix(strings.TrimSpace(line), planeCookies) {
					h.Add("Set-Cookie", line)
				}
			}
			// The panel shows it in a frame, which such a header forbids.
			h.Del("X-Frame-Options")
			policies := h.Values("Content-Security-Policy")
			h.Del("Content-Security-Policy")
			for _, policy := range policies {
				if policy = withoutFrameAncestors(policy); policy != "" {
					h.Add("Content-Security-Policy", policy)
				}
			}
			addPickScript(resp)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			text := "The machine did not answer. Reload the preview from Tandemesh."
			var refused portRefusedError
			if errors.As(err, &refused) {
				text = fmt.Sprintf("Nothing answers on port %d of the machine. Start the dev server, then reload.", p.port)
			}
			previewPage(w, http.StatusBadGateway, text)
		},
	}
}

func withoutFrameAncestors(policy string) string {
	var kept []string
	for _, directive := range strings.Split(policy, ";") {
		directive = strings.TrimSpace(directive)
		if directive != "" && !strings.HasPrefix(strings.ToLower(directive), "frame-ancestors") {
			kept = append(kept, directive)
		}
	}
	return strings.Join(kept, "; ")
}

// portRefusedError is the machine's word that it could not reach the port.
type portRefusedError string

func (e portRefusedError) Error() string { return "connect to the port: " + string(e) }

// dial takes a socket the machine opened and has it connected to the port.
// One that died while it waited is skipped.
func (p *preview) dial(ctx context.Context) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-p.done:
			return nil, net.ErrClosed
		case c := <-p.conns:
			answer, err := c.connect(ctx)
			if err != nil {
				c.close()
				continue
			}
			if answer != "ok" {
				c.close()
				return nil, portRefusedError(answer)
			}
			return previewStream{websocket.NetConn(context.Background(), c.ws, websocket.MessageBinary), c}, nil
		}
	}
}

func (c *previewConn) connect(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := c.ws.Write(ctx, websocket.MessageText, []byte("open")); err != nil {
		return "", err
	}
	_, data, err := c.ws.Read(ctx)
	return string(data), err
}

// agentdPreviewSocket takes one connection a machine opens ahead of its use.
func (s *Server) agentdPreviewSocket(w http.ResponseWriter, r *http.Request) {
	p := s.previews.get(chi.URLParam(r, "id"))
	if p == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "preview not found")
		return
	}
	// Daemons are not browsers; machineAuth checked that the preview is of
	// this machine.
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	c := &previewConn{ws: ws, done: make(chan struct{})}
	defer c.close()
	select {
	case p.conns <- c:
	default:
		return // more than are ever needed at once
	}
	select {
	case <-c.done:
	case <-p.done:
	}
}
