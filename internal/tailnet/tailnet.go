// Package tailnet runs an embedded Tailscale node so the plane can be reached
// over a tailnet without the Tailscale app on the computer. The node is only
// a transport: requests over it pass through the same authentication as any
// other.
package tailnet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"tailscale.com/logtail"
	"tailscale.com/tsnet"
)

// Config is the embedded node's configuration.
type Config struct {
	Enabled  bool
	Hostname string
	// Dir holds the node key and state; it is a secret like the master key.
	Dir     string
	AuthKey string
	// ControlURL points at Headscale or another control server; empty means
	// Tailscale's own.
	ControlURL string
	// HTTPS serves with a tailnet certificate on port 443 instead of plain
	// HTTP on port 80. The certificate publishes the hostname in Certificate
	// Transparency logs, so it is opt-in.
	HTTPS bool
	// Funnel opens the webhook paths, and only those, to the internet
	// through Tailscale Funnel, so platforms can deliver webhooks to a plane
	// on a laptop. Deliveries must be signed.
	Funnel bool
	// FunnelGuests opens the guest API the same way, so people invited to a
	// workspace reach it without Tailscale.
	FunnelGuests bool
}

// Node states reported by Status.
const (
	StateOff        = "off"
	StateStarting   = "starting"
	StateNeedsLogin = "needs_login"
	StateRunning    = "running"
	StateError      = "error"
)

// Status is what the console shows about the node.
type Status struct {
	State     string   `json:"state"`
	Hostname  string   `json:"hostname,omitempty"`
	DNSName   string   `json:"dnsName,omitempty"`
	Addresses []string `json:"addresses,omitempty"`
	// URLs are where the plane answers on the tailnet, addresses first:
	// iOS refuses plain HTTP to names but not to IP addresses.
	URLs     []string `json:"urls,omitempty"`
	LoginURL string   `json:"loginUrl,omitempty"`
	// Account is who the node is signed in as, such as alice@github.
	Account    string `json:"account,omitempty"`
	ControlURL string `json:"controlUrl,omitempty"`
	HTTPS      bool   `json:"https"`
	Error      string `json:"error,omitempty"`
	// FunnelURL is the plane's public address once Funnel is open;
	// FunnelError says why it is not, and FunnelSetupURL is where to allow it.
	FunnelURL      string `json:"funnelUrl,omitempty"`
	FunnelError    string `json:"funnelError,omitempty"`
	FunnelSetupURL string `json:"funnelSetupUrl,omitempty"`
}

// Node is a running embedded node. A nil *Node reports StateOff.
type Node struct {
	cfg    Config
	srv    *tsnet.Server
	http   *http.Server
	mu     sync.Mutex
	failed error
	// funnel is the public address once Funnel listens; funnelErr is why it
	// does not.
	funnel      string
	funnelErr   error
	funnelSetup string
	funnelSrv   *http.Server
	// stop ends the wait for Funnel.
	stop     chan struct{}
	stopOnce sync.Once
	// dial reaches tailnet addresses; tests replace it.
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
	log  *slog.Logger
}

// newServer prepares a node without starting it.
func newServer(cfg Config, log *slog.Logger) (*tsnet.Server, error) {
	if cfg.Dir == "" {
		return nil, errors.New("tailscale: no state directory")
	}
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("tailscale state dir: %w", err)
	}
	// tsnet uploads client logs to Tailscale unless built without logtail.
	// Tandemesh sends nothing home, so turn uploads off for the process
	// before the node starts.
	logtail.Disable()
	return &tsnet.Server{
		Dir:        cfg.Dir,
		Hostname:   cfg.Hostname,
		AuthKey:    cfg.AuthKey,
		ControlURL: cfg.ControlURL,
		Logf:       func(string, ...any) {},
		UserLogf: func(format string, args ...any) {
			log.Info("tailscale: " + strings.TrimSpace(fmt.Sprintf(format, args...)))
		},
	}, nil
}

// Start brings up the node and serves handler on it. It returns once the
// listener exists; login and connection continue in the background.
func Start(cfg Config, handler http.Handler, log *slog.Logger) (*Node, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	srv, err := newServer(cfg, log)
	if err != nil {
		return nil, err
	}
	n := &Node{cfg: cfg, srv: srv, stop: make(chan struct{})}
	var ln net.Listener
	if cfg.HTTPS {
		ln, err = srv.ListenTLS("tcp", ":443")
	} else {
		ln, err = srv.Listen("tcp", ":80")
	}
	if err != nil {
		_ = srv.Close()
		return nil, fmt.Errorf("tailscale listen: %w", err)
	}
	n.http = &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := n.http.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("tailscale serve", "err", err)
			n.mu.Lock()
			n.failed = err
			n.mu.Unlock()
		}
	}()
	if cfg.Funnel || cfg.FunnelGuests {
		// Funnel waits until the node is signed in, so it opens in the
		// background; Status reports how it went.
		go n.openFunnel(handler, log)
	}
	return n, nil
}

// Listen serves another port on the node, with TLS if the node uses it.
func (n *Node) Listen(port int) (net.Listener, error) {
	addr := fmt.Sprintf(":%d", port)
	if n.cfg.HTTPS {
		return n.srv.ListenTLS("tcp", addr)
	}
	return n.srv.Listen("tcp", addr)
}

// funnelRetry is how soon to look again whether the tailnet allows Funnel.
const funnelRetry = 10 * time.Second

func (n *Node) openFunnel(handler http.Handler, log *slog.Logger) {
	var ln net.Listener
	for {
		var err error
		if ln, err = n.srv.ListenFunnel("tcp", ":443", tsnet.FunnelOnly()); err == nil {
			break
		}
		// Usually the tailnet does not allow it yet. Tailscale has a page that
		// does, and it opens here once someone agreed there.
		setup := n.funnelSetupURL()
		n.mu.Lock()
		if n.funnelErr == nil || n.funnelErr.Error() != err.Error() {
			log.Warn("tailscale funnel", "err", err)
		}
		n.funnelErr, n.funnelSetup = err, setup
		n.mu.Unlock()
		select {
		case <-n.stop:
			return
		case <-time.After(funnelRetry):
		}
	}
	domain := ""
	if domains := n.srv.CertDomains(); len(domains) > 0 {
		domain = domains[0]
	}
	srv := &http.Server{Handler: FunnelOnly(handler, n.cfg.Funnel, n.cfg.FunnelGuests), ConnContext: withClient,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	n.mu.Lock()
	n.funnel, n.funnelSrv, n.funnelErr, n.funnelSetup = "https://"+domain, srv, nil, ""
	n.mu.Unlock()
	log.Info("tailscale funnel open", "url", "https://"+domain)
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("tailscale funnel serve", "err", err)
		n.mu.Lock()
		n.funnel, n.funnelErr = "", err
		n.mu.Unlock()
	}
}

// funnelSetupURL is Tailscale's page to allow Funnel, or "" when the control
// server has none.
func (n *Node) funnelSetupURL() string {
	lc, err := n.srv.LocalClient()
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := lc.QueryFeature(ctx, "funnel")
	if err != nil || !strings.HasPrefix(res.URL, "https://") {
		return ""
	}
	return res.URL
}

// FunnelURL is the public address webhooks reach the plane at, or "".
func (n *Node) FunnelURL() string {
	if n == nil || !n.cfg.Funnel {
		return ""
	}
	return n.publicURL()
}

// GuestURL is the public address guests reach the plane at, or "".
func (n *Node) GuestURL() string {
	if n == nil || !n.cfg.FunnelGuests {
		return ""
	}
	return n.publicURL()
}

func (n *Node) publicURL() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.funnel
}

// Join brings up a node that only dials out, and waits until it is on the
// tailnet. Without an auth key that means until someone opens the login URL
// it logs.
func Join(ctx context.Context, cfg Config, log *slog.Logger) (*Node, error) {
	n, err := Begin(cfg, log)
	if err != nil {
		return nil, err
	}
	if _, err := n.srv.Up(ctx); err != nil {
		_ = n.srv.Close()
		return nil, fmt.Errorf("join tailnet: %w", err)
	}
	return n, nil
}

// Begin starts a node that only dials out and returns at once; Status
// reports its login URL while it waits for one. Apps use it so they can
// show the URL instead of blocking.
func Begin(cfg Config, log *slog.Logger) (*Node, error) {
	srv, err := newServer(cfg, log)
	if err != nil {
		return nil, err
	}
	if err := srv.Start(); err != nil {
		_ = srv.Close()
		return nil, fmt.Errorf("start tailnet node: %w", err)
	}
	return &Node{cfg: cfg, srv: srv, dial: srv.Dial, log: log}, nil
}

// Forward listens on a loopback port and carries every connection to target
// over the tailnet. Processes that know nothing of the node, such as agents
// calling the plane's MCP server, reach target through it. It stops with ctx.
func (n *Node) Forward(ctx context.Context, target string) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("forward listen: %w", err)
	}
	go func() {
		<-ctx.Done()
		_ = ln.Close() // ends the accept loop below
	}()
	go func() {
		for {
			local, err := ln.Accept()
			if err != nil {
				return
			}
			go n.pipe(ctx, local, target)
		}
	}()
	return ln.Addr().String(), nil
}

func (n *Node) pipe(ctx context.Context, local net.Conn, target string) {
	defer local.Close()
	dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	remote, err := n.dial(dctx, "tcp", target)
	cancel()
	if err != nil {
		// The caller only sees its connection close, so say why here.
		if n.log != nil {
			n.log.Warn("tailscale: cannot reach "+target, "err", err)
		}
		return
	}
	defer remote.Close()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(remote, local); done <- struct{}{} }()
	go func() { _, _ = io.Copy(local, remote); done <- struct{}{} }()
	<-done // either side closing ends the pair; the defers close both
}

// Status asks the node for its state. It never fails; problems are reported
// in the result.
func (n *Node) Status(ctx context.Context) Status {
	if n == nil {
		return Status{State: StateOff}
	}
	out := Status{State: StateStarting, Hostname: n.cfg.Hostname, ControlURL: n.cfg.ControlURL, HTTPS: n.cfg.HTTPS}
	n.mu.Lock()
	failed := n.failed
	out.FunnelURL = n.funnel
	if n.funnelErr != nil {
		out.FunnelError, out.FunnelSetupURL = n.funnelErr.Error(), n.funnelSetup
	}
	n.mu.Unlock()
	if failed != nil {
		out.State, out.Error = StateError, failed.Error()
		return out
	}
	lc, err := n.srv.LocalClient()
	if err != nil {
		out.State, out.Error = StateError, err.Error()
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	st, err := lc.StatusWithoutPeers(ctx)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	switch st.BackendState {
	case "Running":
		out.State = StateRunning
	case "NeedsLogin", "NeedsMachineAuth":
		out.State = StateNeedsLogin
	}
	out.LoginURL = st.AuthURL
	for _, ip := range st.TailscaleIPs {
		out.Addresses = append(out.Addresses, ip.String())
	}
	if st.Self != nil {
		out.DNSName = strings.TrimSuffix(st.Self.DNSName, ".")
		if u, ok := st.User[st.Self.UserID]; ok {
			out.Account = u.LoginName
		}
	}
	out.URLs = urls(out.Addresses, out.DNSName, n.cfg.HTTPS)
	return out
}

// urls lists where the plane answers: IPv4 addresses for plain HTTP, the
// tailnet name for HTTPS since its certificate is issued for the name.
func urls(addresses []string, dnsName string, https bool) []string {
	if https {
		if dnsName == "" {
			return nil
		}
		return []string{"https://" + dnsName}
	}
	var out []string
	for _, addr := range addresses {
		if ip := net.ParseIP(addr); ip != nil && ip.To4() != nil {
			out = append(out, "http://"+addr)
		}
	}
	if dnsName != "" {
		out = append(out, "http://"+dnsName)
	}
	return out
}

// Rebind makes the node look at the network again. Phones call it after
// switching between Wi-Fi and mobile data, where the system may not tell the
// node in time and its connections would hang on the old network.
func (n *Node) Rebind(ctx context.Context) error {
	lc, err := n.srv.LocalClient()
	if err != nil {
		return fmt.Errorf("tailnet local client: %w", err)
	}
	if err := lc.DebugAction(ctx, "rebind"); err != nil {
		return fmt.Errorf("tailnet rebind: %w", err)
	}
	if err := lc.DebugAction(ctx, "restun"); err != nil {
		return fmt.Errorf("tailnet restun: %w", err)
	}
	return nil
}

// Logout signs the node out and asks for a new login URL, so the node can be
// added to another account. Its key expires; the device stays listed as
// expired in the admin console until someone removes it.
func (n *Node) Logout(ctx context.Context) error {
	if n == nil {
		return errors.New("tailnet node is not started")
	}
	lc, err := n.srv.LocalClient()
	if err != nil {
		return fmt.Errorf("tailnet local client: %w", err)
	}
	if err := lc.Logout(ctx); err != nil {
		return fmt.Errorf("tailnet logout: %w", err)
	}
	if err := lc.StartLoginInteractive(ctx); err != nil {
		return fmt.Errorf("tailnet login: %w", err)
	}
	return nil
}

// Close stops serving and takes the node off the tailnet until the next start.
func (n *Node) Close() error {
	if n == nil {
		return nil
	}
	if n.stop != nil {
		n.stopOnce.Do(func() { close(n.stop) })
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if n.http != nil {
		_ = n.http.Shutdown(ctx) // the node closes next; a slow client must not hold it open
	}
	n.mu.Lock()
	funnel := n.funnelSrv
	n.mu.Unlock()
	if funnel != nil {
		_ = funnel.Shutdown(ctx) // as above
	}
	return n.srv.Close()
}
