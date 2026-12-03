package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// newInstallServer is a desktop-like plane: every API call needs the local token.
func newInstallServer(t *testing.T, releaseURL string) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{User: "me", LocalToken: "desk-token", AgentdReleaseURL: releaseURL}
	ts := httptest.NewServer(New(cfg, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Router())
	t.Cleanup(ts.Close)
	return ts
}

func TestInstallerMatchesThePlaneRelease(t *testing.T) {
	gh := defaultAgentdReleaseURL
	tests := []struct {
		base, version string
		want          agentdInstaller
	}{
		{gh, "0.2.0", agentdInstaller{Shell: gh + "/v0.2.0/install-agentd.sh", PowerShell: gh + "/v0.2.0/install-agentd.ps1", Version: "0.2.0"}},
		{gh, "v0.2.0-rc.1", agentdInstaller{Shell: gh + "/v0.2.0-rc.1/install-agentd.sh", PowerShell: gh + "/v0.2.0-rc.1/install-agentd.ps1", Version: "0.2.0-rc.1"}},
		// Development builds have no release: newest released agentd.
		{gh, "0.1.0-12-gabc1234", agentdInstaller{Shell: devInstallerBase + "/install-agentd.sh", PowerShell: devInstallerBase + "/install-agentd.ps1"}},
		{gh, "0.1.0-dev", agentdInstaller{Shell: devInstallerBase + "/install-agentd.sh", PowerShell: devInstallerBase + "/install-agentd.ps1"}},
		// A mirror serves the installer and tells it where releases are.
		{"https://mirror.example/rel/", "0.2.0", agentdInstaller{
			Shell: "https://mirror.example/rel/v0.2.0/install-agentd.sh", PowerShell: "https://mirror.example/rel/v0.2.0/install-agentd.ps1",
			Version: "0.2.0", ReleaseURL: "https://mirror.example/rel",
		}},
	}
	for _, tc := range tests {
		if got := installerFor(tc.base, tc.version); got != tc.want {
			t.Errorf("installerFor(%q, %q) = %+v, want %+v", tc.base, tc.version, got, tc.want)
		}
	}
}

func TestSystemInfoTellsTheHostsPageWhichInstallerToUse(t *testing.T) {
	defer func(old string) { Version = old }(Version)
	Version = "0.3.0"
	ts := newInstallServer(t, defaultAgentdReleaseURL)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/system/info", nil)
	req.Header.Set("Authorization", "Bearer desk-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var info struct {
		Version   string          `json:"version"`
		Installer agentdInstaller `json:"agentdInstaller"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		t.Fatal(err)
	}
	if info.Version != "0.3.0" || info.Installer.Version != "0.3.0" || !strings.HasSuffix(info.Installer.Shell, "/v0.3.0/install-agentd.sh") {
		t.Fatalf("system info = %+v", info)
	}
}

func TestPlaneServesNoInstallerOrBinaries(t *testing.T) {
	ts := newInstallServer(t, defaultAgentdReleaseURL)
	for _, path := range []string{"/install/agentd.sh?token=x", "/download/agentd/linux/amd64"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			t.Fatalf("%s = 200; machines install from releases", path)
		}
	}
}

// The installer in the repository is what releases publish; keep the options
// the Hosts page passes in it.
func TestInstallScriptsTakeThePlaneFromTheCommand(t *testing.T) {
	for file, wants := range map[string][]string{
		"install-agentd.sh":  {"--plane)", "--token)", "--version)", "--release-url)", "--no-terminal)", "agentd-checksums.txt", "launchctl bootstrap", "systemctl --user enable", "-runner acp"},
		"install-agentd.ps1": {"[string]$Plane", "[string]$Token", "[string]$Version", "[string]$ReleaseUrl", "[switch]$NoTerminal", "agentd-checksums.txt", "Register-ScheduledTask"},
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "scripts", file))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
	}
}
