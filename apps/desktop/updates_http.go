package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// updateController lets the web UI check for and install updates through
// the desktop server, alongside the tray menu and the background check.
type updateController struct {
	mu      sync.Mutex
	app     *application.App
	pending *updateManifest
	// progress is the update under way, or the one that failed last.
	progress updateProgress
	// installPackage replaces installUpdate in tests.
	installPackage func(string) error
}

const (
	updateDownloading = "downloading"
	updateInstalling  = "installing"
	updateRestarting  = "restarting"
	updateFailed      = "failed"
)

type updateProgress struct {
	// Phase is empty until an update starts.
	Phase    string `json:"phase"`
	Version  string `json:"version,omitempty"`
	Received int64  `json:"received"`
	// Total is 0 when the server does not say how large the download is.
	Total     int64  `json:"total"`
	ElapsedMS int64  `json:"elapsedMs"`
	Error     string `json:"error,omitempty"`
}

type updateStatus struct {
	Version   string `json:"version"`
	Supported bool   `json:"supported"`
	Available string `json:"available,omitempty"`
	Notes     string `json:"notes,omitempty"`
}

func (c *updateController) setApp(app *application.App) {
	c.mu.Lock()
	c.app = app
	c.mu.Unlock()
}

func (c *updateController) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A custom header forces a CORS preflight that this server never
	// answers, so other sites in a browser cannot trigger an install.
	if r.Header.Get("X-Tandemesh-Desktop") != "1" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch {
	case r.URL.Path == "/desktop/update" && r.Method == http.MethodGet:
		c.check(w, r)
	case r.URL.Path == "/desktop/update/progress" && r.Method == http.MethodGet:
		c.mu.Lock()
		progress := c.progress
		c.mu.Unlock()
		writeJSON(w, http.StatusOK, progress)
	case r.URL.Path == "/desktop/update/install" && r.Method == http.MethodPost:
		c.install(w)
	case r.URL.Path == "/desktop/pick-directory" && r.Method == http.MethodPost:
		c.pickDirectory(w, r)
	case r.URL.Path == "/desktop/pick-files" && r.Method == http.MethodPost:
		c.pickFiles(w, r)
	case r.URL.Path == "/desktop/open-url" && r.Method == http.MethodPost:
		c.openURL(w, r)
	case r.URL.Path == "/desktop/privacy-settings" && r.Method == http.MethodPost:
		openPrivacySettings(w)
	case r.URL.Path == "/desktop/open-logs" && r.Method == http.MethodPost:
		c.openLogs(w)
	case r.URL.Path == "/desktop/autostart" && (r.Method == http.MethodGet || r.Method == http.MethodPut):
		autostart(w, r)
	case r.URL.Path == "/desktop/terminals-on-quit" && (r.Method == http.MethodGet || r.Method == http.MethodPut):
		terminalsOnQuit(w, r)
	case r.URL.Path == "/desktop/language" && r.Method == http.MethodPost:
		setLanguage(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (c *updateController) check(w http.ResponseWriter, r *http.Request) {
	status := updateStatus{Version: version}
	if updateManifestURL() == "" {
		writeJSON(w, http.StatusOK, status)
		return
	}
	status.Supported = true
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	manifest, err := findUpdate(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	c.mu.Lock()
	c.pending = manifest
	c.mu.Unlock()
	if manifest != nil {
		status.Available = manifest.Version
		status.Notes = manifest.Notes
	}
	writeJSON(w, http.StatusOK, status)
}

// install starts the update found by the last check.
func (c *updateController) install(w http.ResponseWriter) {
	c.mu.Lock()
	manifest := c.pending
	c.mu.Unlock()
	if manifest == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "no update available; check first"})
		return
	}
	c.start(manifest)
	writeJSON(w, http.StatusAccepted, map[string]string{"version": manifest.Version})
}

// start downloads the update and hands it over in the background, then quits
// so the installer can replace the app and relaunch it. It does nothing while
// an update is already under way.
func (c *updateController) start(manifest *updateManifest) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if phase := c.progress.Phase; phase != "" && phase != updateFailed {
		return
	}
	c.pending = manifest
	c.progress = updateProgress{Phase: updateDownloading, Version: manifest.Version}
	go c.run(manifest)
}

func (c *updateController) run(manifest *updateManifest) {
	started := time.Now()
	pkg, err := downloadUpdate(context.Background(), manifest, func(received, total int64) {
		c.report(func(p *updateProgress) {
			p.Received, p.Total = received, max(total, 0)
			p.ElapsedMS = time.Since(started).Milliseconds()
		})
	})
	if err == nil {
		c.report(func(p *updateProgress) { p.Phase = updateInstalling })
		install := c.installPackage
		if install == nil {
			install = installUpdate
		}
		err = install(pkg)
	}
	if err != nil {
		log.Printf("update: %v", err)
		c.report(func(p *updateProgress) { p.Phase, p.Error = updateFailed, err.Error() })
		return
	}
	c.report(func(p *updateProgress) { p.Phase = updateRestarting })
	c.mu.Lock()
	app := c.app
	c.mu.Unlock()
	if app != nil {
		// Let the page say so before the app goes away.
		keepTerminals.Store(true)
		time.AfterFunc(time.Second, app.Quit)
	}
}

func (c *updateController) report(change func(*updateProgress)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change(&c.progress)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
