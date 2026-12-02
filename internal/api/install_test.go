package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// newInstallServer is a desktop-like plane: every API call needs the local token.
func newInstallServer(t *testing.T, agentdDir string) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{User: "me", LocalToken: "desk-token", AgentdDir: agentdDir,
		AgentdReleaseURL: "https://github.com/acme/tandemesh/releases/download"}
	ts := httptest.NewServer(New(cfg, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Router())
	t.Cleanup(ts.Close)
	return ts
}

func noRedirect() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func TestNewMachineFetchesInstallerWithoutCredentials(t *testing.T) {
	ts := newInstallServer(t, t.TempDir())
	resp, err := http.Get(ts.URL + "/install/agentd.sh?token=join-123")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "'join-123'") {
		t.Fatalf("installer = %d %s", resp.StatusCode, body)
	}
	// It runs real agents and survives a reboot as a user service.
	for _, want := range []string{"-runner acp", "launchctl bootstrap", "systemctl --user enable", "TANDEMESH_TERMINAL"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("installer lacks %q", want)
		}
	}
	// Other routes still need the local token.
	if resp, _ := http.Get(ts.URL + "/api/v1/machines"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("machines without token = %d", resp.StatusCode)
	}
}

func TestReleasePlaneSendsMachinesToItsGitHubRelease(t *testing.T) {
	defer func(old string) { Version = old }(Version)
	Version = "0.2.0-rc.1"
	ts := newInstallServer(t, t.TempDir())
	resp, err := noRedirect().Get(ts.URL + "/download/agentd/linux/arm64")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	want := "https://github.com/acme/tandemesh/releases/download/v0.2.0-rc.1/tandemesh-agentd-linux-arm64"
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != want {
		t.Fatalf("download = %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestLocalAgentdCopyWinsOverRelease(t *testing.T) {
	defer func(old string) { Version = old }(Version)
	Version = "0.2.0"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tandemesh-agentd-windows-amd64.exe"), []byte("local build"), 0o755); err != nil {
		t.Fatal(err)
	}
	ts := newInstallServer(t, dir)
	resp, err := noRedirect().Get(ts.URL + "/download/agentd/windows/amd64")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "local build" {
		t.Fatalf("download = %d %q", resp.StatusCode, body)
	}
}

func TestAgentdReleaseURLSkipsDevelopmentBuilds(t *testing.T) {
	for version, want := range map[string]string{
		"0.2.0":             "https://x/v0.2.0/a",
		"v0.2.0-rc.1":       "https://x/v0.2.0-rc.1/a",
		"0.1.0-dev":         "",
		"0.1.0-12-gabc1234": "",
		"0.0.0":             "",
	} {
		if got := agentdReleaseURL("https://x/", version, "a"); got != want {
			t.Errorf("agentdReleaseURL(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestSystemInfoReportsThePlaneVersion(t *testing.T) {
	defer func(old string) { Version = old }(Version)
	Version = "0.3.0"
	ts := newInstallServer(t, t.TempDir())
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/system/info", nil)
	req.Header.Set("Authorization", "Bearer desk-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), `"version":"0.3.0"`) {
		t.Fatalf("system info = %s", body)
	}
}

func TestPlaneServesItsBundledAgentdToMachinesLikeIt(t *testing.T) {
	dir := t.TempDir()
	name := "tandemesh-agentd"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("bundled agentd"), 0o755); err != nil {
		t.Fatal(err)
	}
	defer func(old func() (string, error)) { planeExecutable = old }(planeExecutable)
	planeExecutable = func() (string, error) { return filepath.Join(dir, "tandemesh-plane"), nil }
	ts := newInstallServer(t, t.TempDir())
	resp, err := noRedirect().Get(ts.URL + "/download/agentd/" + runtime.GOOS + "/" + runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "bundled agentd" {
		t.Fatalf("download = %d %q", resp.StatusCode, body)
	}
}
