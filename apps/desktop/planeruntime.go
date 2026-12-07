package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// planeRuntime owns the plane this desktop talks to and the local agentd
// registered with it, and switches both when the user moves the plane.
type planeRuntime struct {
	dataDir string
	secrets planeSecrets
	// fixed is set when the environment pins the plane URL; the user
	// cannot switch it from the app.
	fixed string

	mu         sync.Mutex
	cfg        planeConfig
	configured bool
	plane      *localPlane
	agentd     *localAgentd
	cancel     context.CancelFunc
	target     *url.URL
	auth       string
	agentdErr  string
}

func newPlaneRuntime(dataDir string, secrets planeSecrets, fixed string) *planeRuntime {
	cfg, configured := loadPlaneConfig(dataDir)
	return &planeRuntime{dataDir: dataDir, secrets: secrets, fixed: fixed, cfg: cfg, configured: configured}
}

// start brings up the configured plane. A remote plane that is unreachable
// does not fail the app: the UI still opens and can move the plane back.
func (p *planeRuntime) start() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.startLocked()
}

func (p *planeRuntime) startLocked() error {
	if p.fixed != "" {
		p.target, _ = url.Parse(p.fixed)
		return nil
	}
	if p.cfg.Mode == "remote" {
		p.target, _ = url.Parse(p.cfg.URL)
		p.auth = p.cfg.authHeader()
		ctx, cancel := context.WithCancel(context.Background())
		p.cancel = cancel
		go p.joinRemote(ctx, p.cfg)
		return nil
	}
	plane, err := startLocalPlane(p.secrets, p.cfg.Tailscale)
	if err != nil {
		return err
	}
	p.plane = plane
	p.target, _ = url.Parse(plane.URL)
	p.auth = "Bearer " + p.secrets.Local
	p.agentd = startAgentd(plane.URL, p.dataDir, []string{
		"TANDEMESH_LOCAL_TOKEN=" + p.secrets.Local,
		"TANDEMESH_JOIN_TOKEN=" + p.secrets.Join,
	})
	return nil
}

// joinRemote registers this computer's agentd with the remote plane,
// retrying while the plane is unreachable.
func (p *planeRuntime) joinRemote(ctx context.Context, cfg planeConfig) {
	for delay := 2 * time.Second; ; delay = min(delay*2, time.Minute) {
		token, err := remoteJoinToken(ctx, cfg)
		if err == nil {
			p.mu.Lock()
			if ctx.Err() == nil {
				// Only the one-time token goes along; the plane credential
				// stays with the desktop.
				p.agentd = startAgentd(cfg.URL, p.dataDir, []string{"TANDEMESH_JOIN_TOKEN=" + token})
				p.agentdErr = ""
			}
			p.mu.Unlock()
			return
		}
		log.Printf("remote plane join: %v", err)
		p.mu.Lock()
		p.agentdErr = err.Error()
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (p *planeRuntime) stopLocked() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.agentd.Stop()
	p.agentd = nil
	p.plane.Stop()
	p.plane = nil
	p.agentdErr = ""
}

func (p *planeRuntime) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopLocked()
}

// current is where the proxy sends API traffic and the credential it adds.
func (p *planeRuntime) current() (*url.URL, string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.target, p.auth, p.cfg.Mode == "remote" && p.fixed == ""
}

type planeStatus struct {
	Configured bool   `json:"configured"`
	Switchable bool   `json:"switchable"`
	Mode       string `json:"mode"`
	URL        string `json:"url,omitempty"`
	Auth       string `json:"auth,omitempty"`
	Agentd     bool   `json:"agentd"`
	AgentdErr  string `json:"agentdError,omitempty"`
	// AccessToken lets another desktop on the LAN use this plane as its
	// remote plane. The page already runs with it.
	AccessToken string `json:"accessToken,omitempty"`
	// LocalURL is the local plane's own address, which keeps its port across
	// restarts unlike this app's server; AI tools on this computer use it.
	LocalURL string `json:"localUrl,omitempty"`
	// Hostname is the name this computer's agentd registers under, so the UI
	// can tell it apart from other desktops sharing the plane.
	Hostname string `json:"hostname,omitempty"`
	// Tailscale is the local plane's embedded tailnet node setting.
	Tailscale tailscaleSetting `json:"tailscale"`
}

func (p *planeRuntime) status() planeStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := planeStatus{Configured: p.configured, Switchable: p.fixed == "", Mode: p.cfg.Mode, Agentd: p.agentd != nil, AgentdErr: p.agentdErr, Hostname: agentdHostname(), Tailscale: p.cfg.Tailscale}
	if p.fixed != "" {
		s.Configured, s.Mode, s.URL = true, "remote", p.fixed
	} else if p.cfg.Mode == "remote" {
		s.URL, s.Auth = p.cfg.URL, p.cfg.Auth
	} else {
		s.AccessToken = p.secrets.Local
		if p.target != nil {
			s.LocalURL = p.target.String()
		}
	}
	return s
}

// apply saves the choice and moves to it. Choosing what is already running
// only records the choice.
func (p *planeRuntime) apply(cfg planeConfig) error {
	if err := savePlaneConfig(p.dataDir, cfg); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	same := cfg == p.cfg && (cfg.Mode != "local" || p.plane != nil)
	p.cfg, p.configured = cfg, true
	if same {
		return nil
	}
	p.stopLocked()
	return p.startLocked()
}

// setTailscale saves the embedded node setting and restarts a local plane
// with it; the listen address changes with it, so a restart is needed.
func (p *planeRuntime) setTailscale(ts tailscaleSetting) error {
	ts.ControlURL = strings.TrimSpace(ts.ControlURL)
	if ts.ControlURL != "" {
		u, err := url.Parse(ts.ControlURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("control server must be an http(s) URL")
		}
	}
	p.mu.Lock()
	cfg := p.cfg
	p.mu.Unlock()
	cfg.Tailscale = ts
	return p.apply(cfg)
}

type planeRequestBody struct {
	Mode       string `json:"mode"`
	URL        string `json:"url"`
	Credential string `json:"credential"`
	// Migrate copies the local plane's data to the remote before switching.
	Migrate bool `json:"migrate"`
	History bool `json:"history"`
}

// resolve turns a request into a tested config. An empty credential for the
// remote already in use keeps the saved one, since the UI never shows it.
func (p *planeRuntime) resolve(ctx context.Context, body planeRequestBody) (planeConfig, string, error) {
	p.mu.Lock()
	// Moving the plane keeps the Tailscale choice for when it is local again.
	ts := p.cfg.Tailscale
	p.mu.Unlock()
	if body.Mode != "remote" {
		return planeConfig{Mode: "local", Tailscale: ts}, "", nil
	}
	cfg := planeConfig{Mode: "remote", URL: body.URL, Credential: body.Credential, Tailscale: ts}
	p.mu.Lock()
	if cfg.Credential == "" && p.cfg.Mode == "remote" {
		if u, err := normalizePlaneURL(cfg.URL); err == nil && u == p.cfg.URL {
			cfg.Credential = p.cfg.Credential
		}
	}
	p.mu.Unlock()
	return probePlane(ctx, cfg)
}

func (p *planeRuntime) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Tandemesh-Desktop") != "1" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch {
	case r.URL.Path == "/desktop/plane" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, p.status())
	case r.URL.Path == "/desktop/plane/tailscale" && r.Method == http.MethodPut:
		if p.fixed != "" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "the plane is set by TANDEMESH_PLANE_URL"})
			return
		}
		var ts tailscaleSetting
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&ts); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := p.setTailscale(ts); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, p.status())
	case r.URL.Path == "/desktop/plane/test" && r.Method == http.MethodPost,
		r.URL.Path == "/desktop/plane" && r.Method == http.MethodPut:
		if p.fixed != "" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "the plane is set by TANDEMESH_PLANE_URL"})
			return
		}
		var body planeRequestBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		cfg, version, err := p.resolve(r.Context(), body)
		if err != nil {
			status := http.StatusBadGateway
			if errors.Is(err, errPlaneUnauthorized) {
				status = http.StatusUnauthorized
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if r.Method == http.MethodPut {
			if body.Migrate && cfg.Mode == "remote" {
				if err := p.migrate(r.Context(), cfg, body.History); err != nil {
					writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
					return
				}
			}
			if err := p.apply(cfg); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, p.status())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"version": version, "auth": cfg.Auth})
	default:
		http.NotFound(w, r)
	}
}

// migrate moves the running local plane's data to the remote one; the
// switch only happens once that succeeded.
func (p *planeRuntime) migrate(ctx context.Context, remote planeConfig, history bool) error {
	p.mu.Lock()
	plane := p.plane
	p.mu.Unlock()
	if plane == nil {
		return errors.New("only the plane running on this computer can be migrated")
	}
	total, err := migrateToRemote(ctx, plane.URL, p.secrets.Local, remote, history)
	if err != nil {
		return err
	}
	log.Printf("migrated %d rows to %s", total, remote.URL)
	return nil
}
