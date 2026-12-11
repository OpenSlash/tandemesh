package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStartupPageUntilReady(t *testing.T) {
	results := make(chan error)
	boot := &startup{dataDir: t.TempDir(), run: func() error { return <-results }}
	srv := httptest.NewServer(boot.until(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "console") })))
	defer srv.Close()

	call := func(method, path string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, nil)
		req.Header.Set("X-Tandemesh-Desktop", "1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	waitFor := func(state string) string {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			var got struct{ State, Error string }
			_, body := call(http.MethodGet, "/desktop/startup")
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			if got.State == state {
				return got.Error
			}
		}
		t.Fatalf("never %s", state)
		return ""
	}

	boot.launch()
	waitFor("starting")
	if _, body := call(http.MethodGet, "/tasks"); body != startupPage {
		t.Fatalf("page while starting: %q", body)
	}
	if status, _ := call(http.MethodGet, "/api/v1/tasks"); status != http.StatusServiceUnavailable {
		t.Fatalf("API while starting: %d", status)
	}
	results <- errors.New("port taken")
	if reason := waitFor("failed"); reason != "port taken" {
		t.Fatalf("reason %q", reason)
	}
	call(http.MethodPost, "/desktop/startup/retry")
	results <- nil
	waitFor("ready")
	if _, body := call(http.MethodGet, "/tasks"); body != "console" {
		t.Fatalf("page once ready: %q", body)
	}
}

func TestStartupFailurePageCarriesTheReason(t *testing.T) {
	page := startupFailure(errors.New(`listen: "x" </script>`))
	if strings.Contains(page, "const failure = null") || strings.Contains(page, `"x" </script>`) {
		t.Fatal("the reason is missing or not escaped")
	}
}

func TestWindowBackgroundFollowsTheTheme(t *testing.T) {
	dir := t.TempDir()
	dark := windowBackground(dir)
	rememberTheme(dir, "light")
	if windowBackground(dir) == dark {
		t.Fatal("still dark")
	}
	rememberTheme(dir, "nonsense")
	if windowBackground(dir) == dark {
		t.Fatal("forgot the theme")
	}
}

func TestStoppedPlaneDoesNotStart(t *testing.T) {
	rt := newPlaneRuntime(t.TempDir(), planeSecrets{}, "http://127.0.0.1:1")
	rt.stop()
	if err := rt.start(); err == nil {
		t.Fatal("started while quitting")
	}
}

func TestPlaneThatExitsSaysWhy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs a shell script")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	bin := filepath.Join(home, "plane")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho starting\necho database is locked\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TANDEMESH_PLANE_BIN", bin)
	// Not the usual port: a plane this computer runs would answer there.
	port, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dataDirPath(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDirPath(), "plane.port"), []byte(strconv.Itoa(port)), 0o600); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	_, err = startLocalPlane(planeSecrets{}, tailscaleSetting{})
	if err == nil || !strings.HasSuffix(err.Error(), ": database is locked") {
		t.Fatalf("err = %v", err)
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Fatalf("noticed after %s", took)
	}
}
