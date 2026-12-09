package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

func tailscaleTestServer(t *testing.T, cfg config.Config) *Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "tailscale.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg.User = "me"
	return New(cfg, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// Without the embedded node the status says so instead of failing.
func TestTailscaleStatusOff(t *testing.T) {
	srv := tailscaleTestServer(t, config.Config{Listen: "127.0.0.1:8080"})
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	resp, err := http.Get(ts.URL + "/api/v1/tailscale")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got tailnet.Status
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || got.State != tailnet.StateOff {
		t.Fatalf("status %d, %+v", resp.StatusCode, got)
	}
}

// Signing out a node that is not running is refused, not a crash.
func TestTailscaleLogoutWithoutNode(t *testing.T) {
	srv := tailscaleTestServer(t, config.Config{Listen: "127.0.0.1:8080"})
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	resp, err := http.Post(ts.URL+"/api/v1/tailscale/logout", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("logout without a node = %d, want 409", resp.StatusCode)
	}
}

// A plane that listens on loopback only cannot be reached on the LAN, so
// pairing must not offer LAN addresses the phone would wait on.
func TestPairingHostsSkipLANWhenLoopback(t *testing.T) {
	srv := tailscaleTestServer(t, config.Config{Listen: "127.0.0.1:8080"})
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/v1/mobile/pairings", nil)
	for _, host := range srv.mobileHosts(req) {
		if host.Kind == "lan" || host.Kind == "request" {
			t.Fatalf("loopback plane offered %+v", host)
		}
	}
}
