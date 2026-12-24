package main

import (
	"encoding/json"
	"net/http"
	"sync"
)

var (
	autostartMu sync.Mutex
	// onAutostart keeps the tray's checkbox in step with the settings page.
	onAutostart func(enabled bool)
)

// autostart reports or changes whether the app starts at login. It answers
// with what the system says afterwards: macOS lets the person turn it off
// in System Settings.
func autostart(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := setAutostart(body.Enabled); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	enabled := isAutostartEnabled()
	autostartMu.Lock()
	hook := onAutostart
	autostartMu.Unlock()
	if hook != nil {
		hook(enabled)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": enabled})
}
