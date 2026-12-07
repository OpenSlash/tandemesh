package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"

	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

// joinTailnet brings up agentd's own tailnet node and returns a loopback URL
// that reaches the plane through it. Everything that talks to the plane,
// including live sessions and agents calling its MCP server, uses that URL,
// so none of them needs to know about the node.
func joinTailnet(ctx context.Context, cfg tailnet.Config, plane string, log *slog.Logger) (*tailnet.Node, string, error) {
	target, err := tailnetTarget(plane)
	if err != nil {
		return nil, "", err
	}
	log.Info("joining the tailnet", "hostname", cfg.Hostname, "plane", plane)
	node, err := tailnet.Join(ctx, cfg, log)
	if err != nil {
		return nil, "", err
	}
	// The forwarder lives as long as the process; the node closes on exit.
	local, err := node.Forward(context.Background(), target)
	if err != nil {
		_ = node.Close()
		return nil, "", err
	}
	log.Info("on the tailnet; reaching the plane through it", "via", local)
	return node, "http://" + local, nil
}

// tailnetTarget is the plane's host and port on the tailnet. Only plain
// HTTP is carried: the forwarder is a loopback address, which an HTTPS
// certificate for the plane's name would not match. WireGuard already
// encrypts the traffic.
func tailnetTarget(plane string) (string, error) {
	u, err := url.Parse(plane)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("plane URL %q is not a URL", plane)
	}
	if u.Scheme != "http" {
		return "", fmt.Errorf("with -tailscale the plane URL must be http://<tailnet address>, not %s", u.Scheme)
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("with -tailscale the plane URL cannot have a path (%s)", u.Path)
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	return net.JoinHostPort(u.Hostname(), port), nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
