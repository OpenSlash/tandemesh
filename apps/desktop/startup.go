package main

import (
	_ "embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed startup.html
var startupTemplate string

// startupPage is the startup page with what it says in every language.
var startupPage = strings.Replace(startupTemplate, "const copies = {}", "const copies = "+startupCopy(), 1)

// startupFailure is the page for a start that failed before there was a
// server to say so.
func startupFailure(err error) string {
	// JSON escapes <, so the reason cannot close the script.
	reason, _ := json.Marshal(err.Error()) // a string always encodes
	return strings.Replace(startupPage, "const failure = null", "const failure = "+string(reason), 1)
}

// startup brings the plane up behind the open window, which shows the
// startup page until it is ready.
type startup struct {
	dataDir string
	run     func() error
	quit    func()

	mu    sync.Mutex
	state string // starting, ready or failed
	err   string
}

// launch starts, or starts again after a failure.
func (s *startup) launch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == "starting" || s.state == "ready" {
		return
	}
	s.state, s.err = "starting", ""
	go func() {
		err := s.run()
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.state = "ready"; err != nil {
			log.Printf("start: %v", err)
			s.state, s.err = "failed", err.Error()
		}
	}()
}

func (s *startup) ready() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state == "ready"
}

// until serves the startup page for next until the plane is ready.
func (s *startup) until(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/desktop/startup" || strings.HasPrefix(r.URL.Path, "/desktop/startup/"):
			s.serveAPI(w, r)
		case s.ready():
			next.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/"), strings.HasPrefix(r.URL.Path, "/ws"),
			strings.HasPrefix(r.URL.Path, "/auth/"), strings.HasPrefix(r.URL.Path, "/desktop/"):
			http.Error(w, "starting", http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write([]byte(startupPage))
		}
	})
}

func (s *startup) serveAPI(w http.ResponseWriter, r *http.Request) {
	// See updateController.ServeHTTP.
	if r.Header.Get("X-Tandemesh-Desktop") != "1" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch r.Method + " " + strings.TrimPrefix(r.URL.Path, "/desktop/startup") {
	case "GET ":
		s.mu.Lock()
		status := map[string]string{"state": s.state, "error": s.err}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, status)
	case "POST /retry":
		s.launch()
		w.WriteHeader(http.StatusAccepted)
	case "POST /quit":
		w.WriteHeader(http.StatusAccepted)
		if s.quit != nil {
			go s.quit()
		}
	case "PUT /theme":
		rememberTheme(s.dataDir, r.URL.Query().Get("is"))
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// The window is made before its page says which theme it has, so the theme is
// remembered for the next launch.

func rememberTheme(dataDir, theme string) {
	if theme != "light" && theme != "dark" {
		return
	}
	if err := os.WriteFile(filepath.Join(dataDir, "desktop.theme"), []byte(theme), 0o600); err != nil {
		log.Printf("remember theme: %v", err)
	}
}

// windowBackground is the remembered theme's --color-bg (web/src/index.css).
func windowBackground(dataDir string) application.RGBA {
	// Without the file, this is a first launch: the console starts dark.
	if theme, _ := os.ReadFile(filepath.Join(dataDir, "desktop.theme")); string(theme) == "light" {
		return application.NewRGB(0xff, 0xff, 0xff)
	}
	return application.NewRGB(0x12, 0x13, 0x16)
}
