package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

// A plane on a laptop takes unsigned webhooks from this computer, but one
// that came from the internet through Funnel must be signed. Funnel
// deliveries carry no console token, so the signature is what lets them in.
func TestFunnelRejectsUnsignedWebhooks(t *testing.T) {
	_, st, srv := newGroupTestServer(t)
	srv.cfg.LocalToken = "console-token"
	if err := st.UpsertConnection(t.Context(), &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true, Status: domain.ConnectionConnected}); err != nil {
		t.Fatal(err)
	}
	local := httptest.NewServer(srv.Router())
	t.Cleanup(local.Close)
	funnel := httptest.NewServer(tailnet.FunnelOnly(srv.Router(), true, false))
	t.Cleanup(funnel.Close)
	post := func(base string) (int, string) {
		t.Helper()
		resp, err := http.Post(base+"/webhooks/github/conn_gh", "application/json", strings.NewReader(`{"action":"opened"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	if code, body := post(funnel.URL); code != http.StatusUnauthorized || !strings.Contains(body, "E_SIG") {
		t.Fatalf("an unsigned delivery through Funnel = %d %s, want the signature check to refuse it", code, body)
	}
	if code, body := post(local.URL); code != http.StatusUnauthorized || strings.Contains(body, "E_SIG") {
		t.Fatalf("a local delivery without the console token = %d %s, want the token check to refuse it", code, body)
	}
}

// A webhook added on the platform by hand comes with a secret the platform
// shows once; saving it on the connection is what verifies its deliveries.
func TestEditingAConnectionSetsItsWebhookSecret(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "secret.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st)
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	if err := st.UpsertConnection(t.Context(), &domain.Connection{ID: "conn_pl", Provider: "plane", Enabled: true, Status: domain.ConnectionConnected}); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/connections/conn_pl", strings.NewReader(`{"webhookSecret":" plane-secret "}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch = %d", resp.StatusCode)
	}
	cred, ok, err := vault.Get(t.Context(), "plane", "webhook:conn_pl")
	if err != nil || !ok || cred.AccessToken != "plane-secret" {
		t.Fatalf("stored secret = %q, %v, %v", cred.AccessToken, ok, err)
	}
}

// A delivery that only says something changed wakes the sync loop at once,
// and many of them while a sync runs ask for just one more.
func TestChangeDeliveryWakesSync(t *testing.T) {
	_, st, srv := newGroupTestServer(t)
	srv.syncSoon(t.Context(), "plane", "conn_pl", "conn_pl", "d1", []byte(`{}`))
	srv.syncSoon(t.Context(), "plane", "conn_pl", "conn_pl", "d2", []byte(`{}`))
	select {
	case <-srv.syncNow:
	default:
		t.Fatal("the sync loop was not woken")
	}
	select {
	case <-srv.syncNow:
		t.Fatal("two deliveries asked for two syncs")
	default:
	}
	deliveries, err := st.ListWebhookDeliveries(t.Context(), "conn_pl", 10)
	if err != nil || len(deliveries) != 2 || deliveries[0].Status != "accepted" {
		t.Fatalf("deliveries = %+v, %v", deliveries, err)
	}
}

// Polling slows down while a connection's webhooks arrive and returns to its
// interval once they stop.
func TestPollingSlowsWhileWebhooksArrive(t *testing.T) {
	_, st, srv := newGroupTestServer(t)
	srv.cfg.SyncInterval = 5 * time.Minute
	conn := &domain.Connection{ID: "conn_pl", Provider: "plane", Enabled: true, Status: domain.ConnectionConnected}
	if err := st.UpsertConnection(t.Context(), conn); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if !srv.syncDue(t.Context(), conn, now) {
		t.Fatal("a connection never polled is not due")
	}
	srv.syncedAt.Store(conn.ID, now)
	if srv.syncDue(t.Context(), conn, now.Add(5*time.Minute)) != true {
		t.Fatal("without webhooks the connection is not polled every five minutes")
	}
	srv.recordDelivery(t.Context(), "plane", conn.ID, "d1", "updated", []byte(`{}`))
	if interval, live := srv.syncInterval(t.Context(), conn, time.Now()); !live || interval != webhookFallback {
		t.Fatalf("interval = %v live=%v, want the webhook fallback", interval, live)
	}
	if srv.syncDue(t.Context(), conn, now.Add(5*time.Minute)) {
		t.Fatal("a connection with live webhooks is still polled every five minutes")
	}
	if !srv.syncDue(t.Context(), conn, now.Add(webhookFallback)) {
		t.Fatal("a connection with live webhooks is never polled")
	}
	if _, live := srv.syncInterval(t.Context(), conn, time.Now().Add(webhookLiveFor+time.Minute)); live {
		t.Fatal("webhooks that stopped still slow polling down")
	}
}
