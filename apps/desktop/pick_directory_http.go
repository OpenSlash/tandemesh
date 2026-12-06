package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// pickFiles opens the native file chooser for files to mention in a
// conversation, anywhere on this computer. No paths means cancelled.
func (c *updateController) pickFiles(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title   string `json:"title"`
		Current string `json:"current"`
	}
	// An empty body is fine: both fields are optional.
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	c.mu.Lock()
	app := c.app
	c.mu.Unlock()
	if app == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "desktop is still starting"})
		return
	}
	dialog := app.Dialog.OpenFile().CanChooseFiles(true).CanChooseDirectories(true)
	if req.Title != "" {
		dialog.SetTitle(req.Title)
	}
	if dir := startDirectory(req.Current); dir != "" {
		dialog.SetDirectory(dir)
	}
	paths, err := dialog.PromptForMultipleSelection()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if paths == nil {
		paths = []string{}
	}
	writeJSON(w, http.StatusOK, map[string][]string{"paths": paths})
}

// pickDirectory opens the native folder chooser so the web UI can fill in a
// path on this machine without typing it. An empty path means cancelled.
func (c *updateController) pickDirectory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title   string `json:"title"`
		Current string `json:"current"`
	}
	// An empty body is fine: both fields are optional.
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	c.mu.Lock()
	app := c.app
	c.mu.Unlock()
	if app == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "desktop is still starting"})
		return
	}
	dialog := app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true)
	if req.Title != "" {
		dialog.SetTitle(req.Title)
	}
	if dir := startDirectory(req.Current); dir != "" {
		dialog.SetDirectory(dir)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}

// startDirectory opens the chooser at the current value when it exists.
func startDirectory(current string) string {
	current = strings.TrimSpace(current)
	if strings.HasPrefix(current, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			current = filepath.Join(home, current[2:])
		}
	}
	if info, err := os.Stat(current); err == nil && info.IsDir() {
		return current
	}
	return ""
}
