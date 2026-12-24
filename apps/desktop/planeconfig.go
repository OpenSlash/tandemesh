package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// planeConfig is where this desktop's plane lives: the one it runs itself,
// or a remote one on a LAN server or in the cloud.
type planeConfig struct {
	Mode       string `json:"mode"` // local | remote
	URL        string `json:"url,omitempty"`
	Credential string `json:"credential,omitempty"`
	Auth       string `json:"auth,omitempty"` // bearer | basic | none
	// Tailscale applies to the plane this desktop runs itself.
	Tailscale tailscaleSetting `json:"tailscale,omitzero"`
	// RemoteTailscale reaches a remote plane through this desktop's own
	// embedded node.
	RemoteTailscale tailscaleSetting `json:"remoteTailscale,omitzero"`
}

// tailscaleSetting turns on the local plane's embedded tailnet node.
type tailscaleSetting struct {
	Enabled bool `json:"enabled"`
	// ControlURL points at Headscale; empty means Tailscale's own.
	ControlURL string `json:"controlUrl,omitempty"`
	// Hostname names the node on the tailnet; empty means tandemesh-<host>.
	Hostname string `json:"hostname,omitempty"`
	// Funnel opens the plane's webhook paths to the internet, so platforms
	// can deliver webhooks to it.
	Funnel bool `json:"funnel,omitempty"`
	// FunnelGuests lets people invited to a workspace reach it from the
	// internet, without Tailscale.
	FunnelGuests bool `json:"funnelGuests,omitempty"`
}

const planeConfigFile = "plane.json"

// loadPlaneConfig reports whether the user has chosen yet. An install that
// already has a local database predates the choice and stays local.
func loadPlaneConfig(dataDir string) (planeConfig, bool) {
	raw, err := os.ReadFile(filepath.Join(dataDir, planeConfigFile))
	if err == nil {
		var cfg planeConfig
		if json.Unmarshal(raw, &cfg) == nil && (cfg.Mode == "local" || cfg.Mode == "remote" && cfg.URL != "") {
			return cfg, true
		}
	}
	if _, err := os.Stat(filepath.Join(dataDir, "tandemesh.db")); err == nil {
		return planeConfig{Mode: "local"}, true
	}
	return planeConfig{Mode: "local"}, false
}

func savePlaneConfig(dataDir string, cfg planeConfig) error {
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	// The credential grants full access to the remote plane.
	return os.WriteFile(filepath.Join(dataDir, planeConfigFile), raw, 0o600)
}

func (c planeConfig) authHeader() string {
	switch c.Auth {
	case "bearer":
		return "Bearer " + c.Credential
	case "basic":
		return "Basic " + base64.StdEncoding.EncodeToString([]byte("admin:"+c.Credential))
	}
	return ""
}

func normalizePlaneURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("plane address must be an http(s) URL")
	}
	return raw, nil
}

var errPlaneUnauthorized = errors.New("the plane rejected the credential")

var planeHTTP = &http.Client{Timeout: 15 * time.Second}

func planeRequest(ctx context.Context, cfg planeConfig, method, path string) ([]byte, int, error) {
	base, err := reachURL(cfg)
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, nil)
	if err != nil {
		return nil, 0, err
	}
	if h := cfg.authHeader(); h != "" {
		req.Header.Set("Authorization", h)
	}
	resp, err := planeHTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return body, resp.StatusCode, err
}

// probePlane finds how the remote plane accepts the credential: a public
// plane takes the admin password, a LAN desktop or server plane takes its
// access token. It returns the config with Auth set and the plane version.
func probePlane(ctx context.Context, cfg planeConfig) (planeConfig, string, error) {
	u, err := normalizePlaneURL(cfg.URL)
	if err != nil {
		return cfg, "", err
	}
	cfg.URL = u
	if cfg.RemoteTailscale.Enabled && remoteTailnetState() != "running" {
		return cfg, "", errTailnetNotReady
	}
	schemes := []string{"bearer", "basic"}
	if cfg.Credential == "" {
		schemes = []string{"none"}
	}
	for _, scheme := range schemes {
		cfg.Auth = scheme
		body, status, err := planeRequest(ctx, cfg, http.MethodGet, "/api/v1/system/info")
		if err != nil {
			return cfg, "", fmt.Errorf("cannot reach the plane: %w", err)
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			continue
		}
		if status != http.StatusOK {
			return cfg, "", fmt.Errorf("not a Tandemesh plane (HTTP %d)", status)
		}
		var info struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &info) != nil || info.Version == "" {
			return cfg, "", fmt.Errorf("not a Tandemesh plane")
		}
		return cfg, info.Version, nil
	}
	return cfg, "", errPlaneUnauthorized
}

// remoteJoinToken asks the remote plane for a one-time token, so the local
// agentd can register there without the plane's shared join secret.
func remoteJoinToken(ctx context.Context, cfg planeConfig) (string, error) {
	body, status, err := planeRequest(ctx, cfg, http.MethodPost, "/api/v1/machines/join-token")
	if err != nil {
		return "", err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return "", fmt.Errorf("join token: HTTP %d", status)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Token == "" {
		return "", fmt.Errorf("join token: empty response")
	}
	return out.Token, nil
}

// migrateToRemote copies the local plane's setup (and, if asked, its
// history) into the remote plane, streaming the bundle from one to the
// other. The passphrase only lives for this transfer.
func migrateToRemote(ctx context.Context, localURL, localToken string, remote planeConfig, history bool) (int, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return 0, err
	}
	passphrase := hex.EncodeToString(buf)
	reqBody, _ := json.Marshal(map[string]any{"passphrase": passphrase, "history": history})
	exportReq, err := http.NewRequestWithContext(ctx, http.MethodPost, localURL+"/api/v1/migration/export", bytes.NewReader(reqBody))
	if err != nil {
		return 0, err
	}
	exportReq.Header.Set("Content-Type", "application/json")
	exportReq.Header.Set("Authorization", "Bearer "+localToken)
	// A large history takes longer than the probe timeout allows.
	client := &http.Client{}
	exported, err := client.Do(exportReq)
	if err != nil {
		return 0, fmt.Errorf("export from the local plane: %w", err)
	}
	defer exported.Body.Close()
	if exported.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(exported.Body, 4096))
		return 0, fmt.Errorf("export from the local plane: HTTP %d %s", exported.StatusCode, msg)
	}
	remoteBase, err := reachURL(remote)
	if err != nil {
		return 0, err
	}
	importReq, err := http.NewRequestWithContext(ctx, http.MethodPost, remoteBase+"/api/v1/migration/import", exported.Body)
	if err != nil {
		return 0, err
	}
	importReq.Header.Set("Content-Type", "application/json")
	importReq.Header.Set("X-Tandemesh-Passphrase", passphrase)
	if h := remote.authHeader(); h != "" {
		importReq.Header.Set("Authorization", h)
	}
	imported, err := client.Do(importReq)
	if err != nil {
		return 0, fmt.Errorf("import into the remote plane: %w", err)
	}
	defer imported.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(imported.Body, 1<<20))
	if imported.StatusCode == http.StatusNotFound {
		return 0, fmt.Errorf("the remote plane is too old to import; upgrade it first")
	}
	if imported.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("import into the remote plane: HTTP %d %s", imported.StatusCode, body)
	}
	var out struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(body, &out)
	return out.Total, nil
}
