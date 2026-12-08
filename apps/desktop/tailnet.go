package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/mobiletailnet"
)

// A remote plane can be reached over the embedded Tailscale node, so a
// computer away from the plane's network needs no Tailscale app. The desktop
// runs the node the mobile app runs and reaches the plane through a loopback
// forwarder; its agentd goes through the same forwarder, so the computer is
// one device on the tailnet.

// childEnv is the environment before the node starts: the node sets cache
// and temp directories for itself (see mobiletailnet), which agentd, its
// agents and the local plane must not inherit.
var childEnv = os.Environ()

var errTailnetNotReady = errors.New("sign in to Tailscale first")

func remoteTailnetDir(dataDir string) string {
	// Not "tailscale": that is the local plane's node, a different device.
	return filepath.Join(dataDir, "tailscale-remote")
}

func startRemoteTailnet(dataDir string, ts tailscaleSetting) error {
	return mobiletailnet.Start(remoteTailnetDir(dataDir), tailnetHostname(agentdHostname()), ts.ControlURL, "")
}

func stopRemoteTailnet() {
	tailnetUp.Store(false)
	mobiletailnet.Stop()
}

// tailnetUp spares requests a status call once the node has connected.
var tailnetUp atomic.Bool

// remoteTailnetStatus is the node's status as the console shows it; "off"
// when it is not started.
func remoteTailnetStatus() json.RawMessage {
	return json.RawMessage(mobiletailnet.Status())
}

func remoteTailnetState() string {
	var st struct {
		State string `json:"state"`
	}
	_ = json.Unmarshal(remoteTailnetStatus(), &st) // Status always returns valid JSON
	return st.State
}

// reachURL is where requests for cfg's plane go: its address, or a loopback
// forwarder to it over the tailnet.
func reachURL(cfg planeConfig) (string, error) {
	if !cfg.RemoteTailscale.Enabled {
		return cfg.URL, nil
	}
	target, err := tailnetTarget(cfg.URL)
	if err != nil {
		return "", err
	}
	port, err := mobiletailnet.Forward(target)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port), nil
}

// tailnetTarget is the plane's host and port on the tailnet. Only plain HTTP
// is carried, as in agentd: the forwarder is a loopback address that an
// HTTPS certificate would not match, and WireGuard already encrypts.
func tailnetTarget(plane string) (string, error) {
	u, err := url.Parse(plane)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("plane address %q is not a URL", plane)
	}
	if u.Scheme != "http" {
		return "", fmt.Errorf("over Tailscale the plane address must be http://<tailnet address>")
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("over Tailscale the plane address cannot have a path")
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	return net.JoinHostPort(u.Hostname(), port), nil
}

// tailnetHostname matches the name agentd picks for its own node
// (internal/config.TailscaleHostname), so the computer shows up the same.
func tailnetHostname(host string) string {
	host = strings.ToLower(strings.SplitN(host, ".", 2)[0])
	var b strings.Builder
	for _, r := range host {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), "-")
	if name == "" {
		return "tandemesh"
	}
	return "tandemesh-" + name
}

func validControlURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("control server must be an http(s) URL")
	}
	return raw, nil
}

// awaitTailnet holds a request for a remote plane over the tailnet while the
// node is still connecting, as it is for a few seconds after launch; without
// it the first requests fail and the app reports the plane unreachable. A
// node waiting for a sign-in is not waited for.
func (p *planeRuntime) awaitTailnet(ctx context.Context) {
	p.mu.Lock()
	on := p.cfg.Mode == "remote" && p.cfg.RemoteTailscale.Enabled && p.fixed == ""
	p.mu.Unlock()
	if !on || tailnetUp.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for {
		switch remoteTailnetState() {
		case "running":
			tailnetUp.Store(true)
			return
		case "starting":
		default:
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
}
