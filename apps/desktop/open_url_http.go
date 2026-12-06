package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
)

// openURL opens a page in the system browser: the console's own pages for
// sign-in flows, which belong where the person is already signed in to the
// platform, and external web links, which the app window does not follow.
func (c *updateController) openURL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !openableURL(req.URL) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only web pages can be opened"})
		return
	}
	c.mu.Lock()
	app := c.app
	c.mu.Unlock()
	if app == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "app is starting"})
		return
	}
	if err := app.Browser.OpenURL(req.URL); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"opened": true})
}

// openableURL allows https pages anywhere and plain http only on this
// computer, never other schemes such as file: that would open local things.
func openableURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		ip := net.ParseIP(u.Hostname())
		return u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	}
	return false
}
