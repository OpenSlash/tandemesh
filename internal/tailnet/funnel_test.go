package tailnet

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"tailscale.com/ipn"
)

// Through Funnel the internet reaches what was opened and nothing else, and
// the handler can tell those requests apart.
func TestFunnelServesOnlyWhatIsOpen(t *testing.T) {
	var reached, via bool
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached, via = true, ViaFunnel(r.Context())
	})
	for _, tc := range []struct {
		method, path     string
		webhooks, guests bool
	}{
		{http.MethodPost, "/webhooks/plane/conn_1", true, false},
		{http.MethodGet, "/webhooks/plane/conn_1", false, false},
		{http.MethodGet, "/api/v1/guest/tasks", false, true},
		{http.MethodPost, "/api/v1/guest/join", false, true},
		{http.MethodGet, "/", false, false},
		{http.MethodPost, "/api/v1/runs", false, false},
		{http.MethodGet, "/api/v1/tasks", false, false},
		{http.MethodGet, "/api/v1/guests", false, false},
		{http.MethodPost, "/webhooksx/plane", false, false},
	} {
		for _, open := range []struct{ webhooks, guests bool }{{true, false}, {false, true}, {true, true}} {
			want := open.webhooks && tc.webhooks || open.guests && tc.guests
			reached, via = false, false
			rec := httptest.NewRecorder()
			FunnelOnly(inner, open.webhooks, open.guests).ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if reached != want || via != want {
				t.Errorf("%s %s with %+v: reached %v, marked %v", tc.method, tc.path, open, reached, via)
			}
			if !want && rec.Code != http.StatusNotFound {
				t.Errorf("%s %s = %d, want 404", tc.method, tc.path, rec.Code)
			}
		}
	}
	if ViaFunnel(httptest.NewRequest(http.MethodPost, "/webhooks/x/y", nil).Context()) {
		t.Fatal("a request from elsewhere counted as through Funnel")
	}
}

func TestLimiterCountsEachClientByTheMinute(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newLimiter(2, func() time.Time { return now })
	for i, want := range []bool{true, true, false} {
		if got := l.allow("a"); got != want {
			t.Fatalf("request %d allowed = %v", i, got)
		}
	}
	if !l.allow("b") {
		t.Fatal("one client's limit stopped another")
	}
	now = now.Add(time.Minute)
	if !l.allow("a") {
		t.Fatal("still refused a minute later")
	}
}

// A guest cannot get around the limit with a header of their own.
func TestFunnelLimitsTheRealClient(t *testing.T) {
	h := FunnelOnly(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), false, true)
	conn := func(addr string) context.Context {
		return withClient(t.Context(), tls.Server(&ipn.FunnelConn{Conn: &net.TCPConn{}, Src: netip.MustParseAddrPort(addr)}, &tls.Config{}))
	}
	ask := func(ctx context.Context) int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/guest/tasks", nil).WithContext(ctx)
		req.Header.Set("X-Forwarded-For", time.Now().String())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for range guestsPerMinute {
		if code := ask(conn("203.0.113.1:1000")); code != http.StatusOK {
			t.Fatalf("refused early: %d", code)
		}
	}
	if code := ask(conn("203.0.113.1:2000")); code != http.StatusTooManyRequests {
		t.Fatalf("over the limit = %d", code)
	}
	if code := ask(conn("203.0.113.2:1000")); code != http.StatusOK {
		t.Fatalf("someone else = %d", code)
	}
}
