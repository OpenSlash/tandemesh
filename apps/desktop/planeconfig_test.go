package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func fakePlane(accept func(*http.Request) bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !accept(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/system/info":
			_, _ = w.Write([]byte(`{"version":"0.1.0-rc.3"}`))
		case "/api/v1/machines/join-token":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"token":"mjt_x"}`))
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestProbePlaneFindsHowTheCredentialIsAccepted(t *testing.T) {
	cases := []struct {
		name   string
		accept func(*http.Request) bool
		want   string
	}{
		{"desktop or LAN plane takes its access token", func(r *http.Request) bool {
			return r.Header.Get("Authorization") == "Bearer secret"
		}, "bearer"},
		{"public plane takes the admin password", func(r *http.Request) bool {
			user, pass, ok := r.BasicAuth()
			return ok && user == "admin" && pass == "secret"
		}, "basic"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakePlane(tc.accept)
			defer srv.Close()
			cfg, version, err := probePlane(context.Background(), planeConfig{Mode: "remote", URL: srv.URL + "/", Credential: "secret"})
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Auth != tc.want || version != "0.1.0-rc.3" || cfg.URL != srv.URL {
				t.Fatalf("got auth=%q version=%q url=%q", cfg.Auth, version, cfg.URL)
			}
			token, err := remoteJoinToken(context.Background(), cfg)
			if err != nil || token != "mjt_x" {
				t.Fatalf("join token %q, %v", token, err)
			}
		})
	}
}

func TestProbePlaneRejectsAWrongCredential(t *testing.T) {
	srv := fakePlane(func(r *http.Request) bool { return false })
	defer srv.Close()
	_, _, err := probePlane(context.Background(), planeConfig{Mode: "remote", URL: srv.URL, Credential: "nope"})
	if !errors.Is(err, errPlaneUnauthorized) {
		t.Fatalf("err = %v", err)
	}
}

func TestExistingInstallsStayOnTheLocalPlane(t *testing.T) {
	dir := t.TempDir()
	if _, configured := loadPlaneConfig(dir); configured {
		t.Fatal("a fresh install must ask where the plane runs")
	}
	if err := os.WriteFile(filepath.Join(dir, "tandemesh.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, configured := loadPlaneConfig(dir)
	if !configured || cfg.Mode != "local" {
		t.Fatalf("got %+v configured=%v", cfg, configured)
	}
	if err := savePlaneConfig(dir, planeConfig{Mode: "remote", URL: "https://plane.example", Credential: "c", Auth: "basic"}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := loadPlaneConfig(dir); cfg.Mode != "remote" || cfg.Credential != "c" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestRemotePlaneGetsTheDesktopsTrafficWithItsCredential(t *testing.T) {
	// No agentd binary: the join still runs, the launch is a no-op.
	t.Setenv("TANDEMESH_AGENTD_BIN", filepath.Join(t.TempDir(), "missing"))
	joined := make(chan struct{}, 1)
	var host string
	srv := fakePlane(func(r *http.Request) bool {
		user, pass, ok := r.BasicAuth()
		if r.URL.Path == "/api/v1/machines/join-token" {
			joined <- struct{}{}
		}
		host = r.Host
		return ok && user == "admin" && pass == "pw"
	})
	defer srv.Close()

	dir := t.TempDir()
	if err := savePlaneConfig(dir, planeConfig{Mode: "remote", URL: srv.URL, Credential: "pw", Auth: "basic"}); err != nil {
		t.Fatal(err)
	}
	rt := newPlaneRuntime(dir, planeSecrets{Local: "local-secret"}, "")
	if err := rt.start(); err != nil {
		t.Fatal(err)
	}
	defer rt.stop()
	mux := http.NewServeMux()
	mux.Handle("/desktop/plane", rt)
	desk, base, err := startDesktopServer("127.0.0.1:0", rt, nil, fstest.MapFS{"index.html": {Data: []byte("ok")}}, mux)
	if err != nil {
		t.Fatal(err)
	}
	defer desk.server.Close()

	resp, err := http.Get(base + "/api/v1/system/info")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("proxied status %d", resp.StatusCode)
	}
	if want := strings.TrimPrefix(srv.URL, "http://"); host != want {
		t.Fatalf("Host %q, want %q", host, want)
	}
	select {
	case <-joined:
	case <-time.After(5 * time.Second):
		t.Fatal("agentd never asked the remote plane for a join token")
	}

	req, _ := http.NewRequest(http.MethodGet, base+"/desktop/plane", nil)
	req.Header.Set("X-Tandemesh-Desktop", "1")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var status planeStatus
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if !status.Configured || status.Mode != "remote" || status.URL != srv.URL || status.AccessToken != "" {
		t.Fatalf("status %+v", status)
	}
}
