package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"time"

	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

// joinTailnet brings up agentd's own tailnet node and returns a loopback URL
// that reaches the plane through it. Everything that talks to the plane,
// including live sessions and agents calling its MCP server, uses that URL,
// so none of them needs to know about the node.
func joinTailnet(ctx context.Context, cfg tailnet.Config, plane string, rep *reporter, log *slog.Logger) (*tailnet.Node, string, error) {
	target, err := tailnetTarget(plane)
	if err != nil {
		return nil, "", err
	}
	log.Info("joining the tailnet", "hostname", cfg.Hostname, "plane", plane)
	node, err := tailnet.Begin(cfg, log)
	if err != nil {
		return nil, "", err
	}
	if err := awaitTailnet(ctx, node, rep, log, time.Second); err != nil {
		_ = node.Close()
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

// awaitTailnet waits until the node is on the tailnet, passing on its
// sign-in link: agentd usually runs as a service, where nobody reads the log.
func awaitTailnet(ctx context.Context, node interface {
	Status(context.Context) tailnet.Status
}, rep *reporter, log *slog.Logger, every time.Duration) error {
	shown := ""
	for {
		st := node.Status(ctx)
		switch st.State {
		case tailnet.StateRunning:
			return nil
		case tailnet.StateError:
			return fmt.Errorf("tailnet node: %s", st.Error)
		case tailnet.StateNeedsLogin:
			if st.LoginURL != "" && st.LoginURL != shown {
				shown = st.LoginURL
				log.Info("sign in to Tailscale to finish joining: open " + st.LoginURL)
				rep.report(progress{State: progressNeedsLogin, LoginURL: st.LoginURL})
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(every):
		}
	}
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
