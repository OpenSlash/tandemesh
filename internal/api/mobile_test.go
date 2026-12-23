package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func TestMobilePairingFlow(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mobile.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{User: "me", LocalToken: "desk-token"}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)

	// Creating a pairing requires the local (desktop) credential.
	resp, err := http.Post(ts.URL+"/api/v1/mobile/pairings", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated pairing status = %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/mobile/pairings", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Authorization", "Bearer desk-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create pairing status = %d body=%s", resp.StatusCode, raw)
	}
	var created struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}
	if created.Code == "" {
		t.Fatal("empty pairing code")
	}

	// Exchanging the code does not require the desktop token.
	exchange, _ := json.Marshal(map[string]string{"code": created.Code, "deviceName": "Pixel", "platform": "android"})
	resp, err = http.Post(ts.URL+"/api/v1/mobile/pairings/exchange", "application/json", bytes.NewReader(exchange))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("exchange status = %d body=%s", resp.StatusCode, raw)
	}
	var token struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &token); err != nil || token.Token == "" {
		t.Fatalf("exchange token: %s %v", raw, err)
	}

	// The bearer token identifies the local user and can list devices.
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/mobile/devices", nil)
	req.Header.Set("Authorization", "Bearer "+token.Token)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Contains(raw, []byte(`"name":"Pixel"`)) {
		t.Fatalf("devices status = %d body=%s", resp.StatusCode, raw)
	}

	// The same code cannot be exchanged twice.
	resp, err = http.Post(ts.URL+"/api/v1/mobile/pairings/exchange", "application/json", bytes.NewReader(exchange))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reused code status = %d", resp.StatusCode)
	}

	// Revoking the device invalidates the token.
	var devices struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &devices); err != nil || len(devices.Items) != 1 {
		t.Fatalf("decode devices: %s %v", raw, err)
	}
	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/mobile/devices/"+devices.Items[0].ID, nil)
	req.Header.Set("Authorization", "Bearer "+token.Token)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke status = %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+token.Token)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token status = %d", resp.StatusCode)
	}
}

func TestMobileFixedPairingCode(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mobile.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{User: "me", LocalToken: "desk-token", MobilePairingCode: "REVW-2026"}
	srv := New(cfg, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)

	exchange := func(code string) int {
		body, _ := json.Marshal(map[string]string{"code": code, "deviceName": "iPhone", "platform": "ios"})
		resp, err := http.Post(ts.URL+"/api/v1/mobile/pairings/exchange", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	// The fixed code works for several phones, in any spelling.
	for _, code := range []string{"REVW-2026", "revw2026"} {
		if status := exchange(code); status != http.StatusOK {
			t.Fatalf("fixed code %q status = %d", code, status)
		}
	}
	if status := exchange("REVW-2027"); status != http.StatusUnauthorized {
		t.Fatalf("wrong code status = %d", status)
	}
}

// The app takes 401 as "this phone was removed", so only a missing or revoked token may
// answer it, never a database that failed for a moment.
func TestMobileTokenCheckFailure(t *testing.T) {
	const token = mobileTokenPrefix + "good"
	cases := []struct {
		name string
		sql  string
		want int
	}{
		{"last-used time cannot be written", `CREATE TRIGGER fail_touch BEFORE UPDATE ON mobile_tokens BEGIN SELECT RAISE(ABORT, 'busy'); END`, http.StatusOK},
		{"token cannot be read", `ALTER TABLE mobile_tokens RENAME TO mobile_tokens_gone`, http.StatusServiceUnavailable},
		{"token revoked", `UPDATE mobile_tokens SET revoked_at_ms = 1`, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "mobile.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			if err := st.Migrate(t.Context()); err != nil {
				t.Fatal(err)
			}
			srv := New(config.Config{User: "me", LocalToken: "desk-token"}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err := st.CreateMobileToken(t.Context(), &domain.MobileToken{ID: "mt_1", UserID: "me", TokenHash: hashCredential(token), DeviceName: "Pixel", Platform: "android", CreatedAtMS: 1}); err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB().ExecContext(t.Context(), tc.sql); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			srv.Router().ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}
