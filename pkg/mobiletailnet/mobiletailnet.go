// Package mobiletailnet is the embedded Tailscale node for the mobile app,
// built with gomobile into an iOS framework and an Android library. The app
// starts the node, shows its login URL, and once it runs asks for a loopback
// port that leads to the plane; fetch and WebSocket then use
// http://127.0.0.1:<port> unchanged. No VPN entitlement is involved: the
// node is a userspace network stack inside the app.
//
// The API uses only strings, ints, bools and errors, which gomobile can bind.
package mobiletailnet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

var (
	mu   sync.Mutex
	node *tailnet.Node
	// ctx lives as long as the node.
	ctx    context.Context
	cancel context.CancelFunc
	// The forwarders live until the node stops or the app resumes, whichever
	// comes first; fcancel closes their listeners.
	fctx    context.Context
	fcancel context.CancelFunc
	ports   map[string]int
)

// Start brings up the node with its state in dir and returns at once. An
// empty controlURL means Tailscale's own; an empty authKey means a login URL
// appears in Status. Starting a running node does nothing.
func Start(dir, hostname, controlURL, authKey string) error {
	mu.Lock()
	defer mu.Unlock()
	if node != nil {
		return nil
	}
	if err := sandboxEnv(dir); err != nil {
		return err
	}
	// The default logger writes to stderr; an app may route it elsewhere
	// (HarmonyOS sends it to hilog).
	n, err := tailnet.Begin(tailnet.Config{Enabled: true, Dir: dir, Hostname: hostname, ControlURL: controlURL, AuthKey: authKey}, slog.Default())
	if err != nil {
		return err
	}
	node, ports = n, map[string]int{}
	ctx, cancel = context.WithCancel(context.Background())
	fctx, fcancel = context.WithCancel(ctx)
	return nil
}

// Status returns the node's state as JSON: state (off, starting,
// needs_login, running, error), loginUrl and addresses.
func Status() string {
	mu.Lock()
	n := node
	mu.Unlock()
	raw, _ := json.Marshal(n.Status(context.Background())) // a Status always marshals
	return string(raw)
}

// Forward returns a loopback port that carries connections to target
// (host:port on the tailnet). The same target keeps its port while the node
// runs.
func Forward(target string) (int, error) {
	mu.Lock()
	defer mu.Unlock()
	if node == nil {
		return 0, errors.New("tailnet node is not started")
	}
	if port, ok := ports[target]; ok {
		return port, nil
	}
	addr, err := node.Forward(fctx, target)
	if err != nil {
		return 0, err
	}
	port, err := portOf(addr)
	if err != nil {
		return 0, err
	}
	ports[target] = port
	return port, nil
}

// NetworkChanged tells a running node that the phone switched networks.
func NetworkChanged() error {
	mu.Lock()
	n, c := node, ctx
	mu.Unlock()
	if n == nil {
		return nil
	}
	return n.Rebind(c)
}

// Resume is for an app coming back from the background. A suspended iOS app
// loses its listening sockets and its UDP sockets go stale, so the loopback
// ports are closed and forgotten (Forward opens new ones) and the node rebinds.
func Resume() error {
	mu.Lock()
	n, c := node, ctx
	if n != nil {
		fcancel()
		fctx, fcancel = context.WithCancel(ctx)
		ports = map[string]int{}
	}
	mu.Unlock()
	if n == nil {
		return nil
	}
	return n.Rebind(c)
}

// Logout signs the node out; Status then shows a new login URL.
func Logout() error {
	mu.Lock()
	n, c := node, ctx
	mu.Unlock()
	if n == nil {
		return errors.New("tailnet node is not started")
	}
	return n.Logout(c)
}

// Stop takes the node off the network; its state stays in dir for the next
// Start.
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if node == nil {
		return
	}
	cancel()
	_ = node.Close() // nothing to report to the app: the node is gone either way
	node, ctx, cancel, fctx, fcancel, ports = nil, nil, nil, nil, nil, nil
}

func portOf(addr string) (int, error) {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(port)
}

// sandboxEnv points the cache and temporary directories under dir when the
// app process has none (Android and HarmonyOS set neither HOME nor TMPDIR):
// Tailscale keeps state there and panics without one.
func sandboxEnv(dir string) error {
	for _, v := range []struct{ name, sub string }{{"XDG_CACHE_HOME", "cache"}, {"TMPDIR", "tmp"}} {
		if os.Getenv(v.name) != "" {
			continue
		}
		d := filepath.Join(dir, v.sub)
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("tailnet %s: %w", v.sub, err)
		}
		if err := os.Setenv(v.name, d); err != nil {
			return fmt.Errorf("tailnet %s: %w", v.sub, err)
		}
	}
	return nil
}
