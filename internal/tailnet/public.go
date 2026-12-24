package tailnet

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"tailscale.com/ipn"
)

// What the internet can reach through Funnel, each only when asked for.
const (
	// WebhookPrefix is where platforms deliver, always signed.
	WebhookPrefix = "/webhooks/"
	// GuestPrefix is what guests of a shared workspace use, with credentials
	// of their own.
	GuestPrefix = "/api/v1/guest/"
)

type funnelKey struct{}

// ViaFunnel says whether a request came from the internet through Funnel,
// where only signed webhooks and guests are accepted.
func ViaFunnel(ctx context.Context) bool {
	via, _ := ctx.Value(funnelKey{}).(bool)
	return via
}

// FunnelOnly serves what the internet may reach and nothing else: the console
// and the rest of the API stay on the tailnet and this computer.
func FunnelOnly(handler http.Handler, webhooks, guests bool) http.Handler {
	limit := newLimiter(guestsPerMinute, time.Now)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case webhooks && r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, WebhookPrefix):
		case guests && strings.HasPrefix(r.URL.Path, GuestPrefix):
			if !limit.allow(clientOf(r)) {
				w.Header().Set("Retry-After", "60")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":{"code":"E_RATE_LIMIT","message":"too many requests, try again in a minute"}}`)) // the caller is gone if it fails
				return
			}
		default:
			http.NotFound(w, r)
			return
		}
		handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), funnelKey{}, true)))
	})
}

type clientKey struct{}

// withClient remembers who is behind a Funnel connection. Its own address is
// Tailscale's relay, and headers are whatever the client wrote.
func withClient(ctx context.Context, c net.Conn) context.Context {
	if t, ok := c.(*tls.Conn); ok {
		c = t.NetConn()
	}
	if f, ok := c.(*ipn.FunnelConn); ok {
		return context.WithValue(ctx, clientKey{}, f.Src.Addr().String())
	}
	return ctx
}

func clientOf(r *http.Request) string {
	if client, ok := r.Context().Value(clientKey{}).(string); ok {
		return client
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr) // "" counts them together
	return host
}

const (
	// guestsPerMinute is well over what the app asks for with a few pages open.
	guestsPerMinute = 300
	// allPerMinute bounds many addresses at once, and what the counts hold.
	allPerMinute = 20 * guestsPerMinute
)

// limiter counts each client's requests in the current minute.
type limiter struct {
	mu    sync.Mutex
	max   int
	now   func() time.Time
	since time.Time
	all   int
	seen  map[string]int
}

func newLimiter(max int, now func() time.Time) *limiter {
	return &limiter{max: max, now: now, seen: map[string]int{}}
}

func (l *limiter) allow(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); now.Sub(l.since) >= time.Minute {
		l.since, l.all, l.seen = now, 0, map[string]int{}
	}
	// A client over its limit does not use up what is left for the others.
	if l.seen[client] >= l.max || l.all >= allPerMinute {
		return false
	}
	l.seen[client]++
	l.all++
	return true
}
