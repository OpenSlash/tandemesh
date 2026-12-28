package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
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

	mu sync.Mutex
	// closed is set once the app quits, so a start still under way ends there.
	closed     bool
	cfg        planeConfig
	configured bool
	plane      *localPlane
	agentd     *localAgentd
	cancel     context.CancelFunc
	target     *url.URL
	// host is the remote plane's own host, sent as Host when target is the
	// tailnet forwarder.
	host      string
	auth      string
	agentdErr string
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
	if p.closed {
		return errors.New("the app is quitting")
	}
	if p.secrets == (planeSecrets{}) {
		secrets, err := loadPlaneSecrets(p.dataDir)
		if err != nil {
			return fmt.Errorf("load plane secrets: %w", err)
		}
		p.secrets = secrets
	}
	return p.startLocked()
}

func (p *planeRuntime) startLocked() error {
	if p.fixed != "" {
		p.target, _ = url.Parse(p.fixed)
		return nil
	}
	if p.cfg.Mode == "remote" {
		p.syncTailnetLocked(p.cfg.RemoteTailscale.Enabled)
		reach, err := reachURL(p.cfg)
		if err != nil {
			// A saved address that no longer suits the node: the UI still
			// opens and can change it.
			log.Printf("remote plane: %v", err)
			reach = p.cfg.URL
		}
		p.target, _ = url.Parse(reach)
		if u, err := url.Parse(p.cfg.URL); err == nil {
			p.host = u.Host
		}
		p.auth = p.cfg.authHeader()
		ctx, cancel := context.WithCancel(context.Background())
		p.cancel = cancel
		go p.joinRemote(ctx, p.cfg, reach)
		return nil
	}
	p.syncTailnetLocked(false)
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
// Over the tailnet agentd uses the desktop's forwarder (reach) rather than
// a node of its own.
func (p *planeRuntime) joinRemote(ctx context.Context, cfg planeConfig, reach string) {
	for delay := 2 * time.Second; ; delay = min(delay*2, time.Minute) {
		token, err := remoteJoinToken(ctx, cfg)
		if err == nil {
			p.mu.Lock()
			if ctx.Err() == nil {
				// Only the one-time token goes along; the plane credential
				// stays with the desktop.
				env := []string{"TANDEMESH_JOIN_TOKEN=" + token}
				if cfg.RemoteTailscale.Enabled {
					env = append(env, "TANDEMESH_PLANE_VIA="+reach)
				}
				p.agentd = startAgentd(cfg.URL, p.dataDir, env)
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
	p.closed = true
	p.stopLocked()
}

// syncTailnetLocked starts or stops the node for a remote plane. Its login
// survives a stop: the state stays in its folder.
func (p *planeRuntime) syncTailnetLocked(on bool) {
	if !on {
		stopRemoteTailnet()
		return
	}
	if err := startRemoteTailnet(p.dataDir, p.cfg.RemoteTailscale); err != nil {
		log.Printf("remote plane tailnet: %v", err)
	}
}

// current is where the proxy sends API traffic, the Host it sends, and the
// credential it adds.
func (p *planeRuntime) current() (*url.URL, string, string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	host := p.host
	if host == "" && p.target != nil {
		host = p.target.Host
	}
	return p.target, host, p.auth, p.cfg.Mode == "remote" && p.fixed == ""
}

// local is whether the plane is the one this desktop runs itself.
func (p *planeRuntime) local() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fixed == "" && p.cfg.Mode != "remote"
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
	// RemoteTailscale is whether a remote plane is reached through this
	// desktop's own node, and RemoteTailnet that node's status.
	RemoteTailscale tailscaleSetting `json:"remoteTailscale"`
	RemoteTailnet   json.RawMessage  `json:"remoteTailnet"`
	// TailnetName is what a node of this computer is called unless renamed.
	TailnetName string `json:"tailnetName"`
}

func (p *planeRuntime) status() planeStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := planeStatus{Configured: p.configured, Switchable: p.fixed == "", Mode: p.cfg.Mode, Agentd: p.agentd != nil, AgentdErr: p.agentdErr, Hostname: agentdHostname(), Tailscale: p.cfg.Tailscale, RemoteTailscale: p.cfg.RemoteTailscale, RemoteTailnet: remoteTailnetStatus(), TailnetName: tailnetHostname(agentdHostname())}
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
		if cfg.Mode == "local" {
			p.syncTailnetLocked(false) // started for a sign-in that was not used
		}
		return nil
	}
	p.stopLocked()
	return p.startLocked()
}

// setTailscale saves the embedded node setting and restarts a local plane
// with it; the listen address changes with it, so a restart is needed.
func (p *planeRuntime) setTailscale(ts tailscaleSetting) error {
	ts, err := validTailscale(ts)
	if err != nil {
		return err
	}
	p.mu.Lock()
	cfg := p.cfg
	p.mu.Unlock()
	cfg.Tailscale = ts
	return p.apply(cfg)
}

// setRemoteTailscale starts this desktop's own node so the user can sign in
// before choosing the remote plane, or stops it when nothing uses it. Only
// the control server is saved here; whether the plane is reached through the
// node is part of the plane choice, so the running connection never changes
// under the form.
func (p *planeRuntime) setRemoteTailscale(ts tailscaleSetting) error {
	ts, err := validTailscale(ts)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	inUse := p.cfg.Mode == "remote" && p.cfg.RemoteTailscale.Enabled
	saved := p.cfg.RemoteTailscale
	if ts.ControlURL != saved.ControlURL || ts.Hostname != saved.Hostname {
		if inUse {
			return errors.New("turn off Tailscale for the current plane before changing its control server or name")
		}
		cfg := p.cfg
		cfg.RemoteTailscale.ControlURL, cfg.RemoteTailscale.Hostname = ts.ControlURL, ts.Hostname
		// Before the first choice nothing is saved, or the next launch
		// would skip onboarding; choosing saves it with the rest.
		if p.configured {
			if err := savePlaneConfig(p.dataDir, cfg); err != nil {
				return err
			}
		}
		p.cfg = cfg
		stopRemoteTailnet() // a running node keeps its control server and name
	}
	if ts.Enabled {
		return startRemoteTailnet(p.dataDir, p.cfg.RemoteTailscale)
	}
	if !inUse {
		stopRemoteTailnet()
	}
	return nil
}

type planeRequestBody struct {
	Mode       string `json:"mode"`
	URL        string `json:"url"`
	Credential string `json:"credential"`
	// Migrate copies the local plane's data to the remote before switching.
	Migrate bool `json:"migrate"`
	History bool `json:"history"`
	// Tailscale reaches the remote plane through this desktop's own node.
	Tailscale bool `json:"tailscale"`
}

// resolve turns a request into a tested config. An empty credential for the
// remote already in use keeps the saved one, since the UI never shows it.
func (p *planeRuntime) resolve(ctx context.Context, body planeRequestBody) (planeConfig, string, error) {
	p.mu.Lock()
	// Moving the plane keeps the Tailscale choices for when it moves back.
	ts, remoteTS := p.cfg.Tailscale, p.cfg.RemoteTailscale
	p.mu.Unlock()
	if body.Mode != "remote" {
		return planeConfig{Mode: "local", Tailscale: ts, RemoteTailscale: remoteTS}, "", nil
	}
	remoteTS.Enabled = body.Tailscale
	if remoteTS.Enabled {
		if err := startRemoteTailnet(p.dataDir, remoteTS); err != nil {
			return planeConfig{}, "", err
		}
	}
	cfg := planeConfig{Mode: "remote", URL: body.URL, Credential: body.Credential, Tailscale: ts, RemoteTailscale: remoteTS}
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
	case r.URL.Path == "/desktop/plane/remote-tailscale" && r.Method == http.MethodPut:
		if p.fixed != "" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "the plane is set by TANDEMESH_PLANE_URL"})
			return
		}
		var ts tailscaleSetting
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&ts); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := p.setRemoteTailscale(ts); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, p.status())
	case r.URL.Path == "/desktop/plane/remote-tailscale/logout" && r.Method == http.MethodPost:
		if err := logoutRemoteTailnet(); err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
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
			} else if errors.Is(err, errTailnetNotReady) {
				status = http.StatusConflict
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
