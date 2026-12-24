package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"golang.org/x/term"
)

// maxLogSize is when the next launch starts a new log and keeps this one as
// the previous.
const maxLogSize = 10 << 20

// logOutput is where the app, its plane and its agentd write. An app opened
// from the Finder or the Start menu has no console, so without a file there
// is nothing to look at after a failure.
var logOutput = os.Stdout

func logDir(dataDir string) string { return filepath.Join(dataDir, "logs") }

// startLogFile sends output to a file, unless a terminal is showing it.
func startLogFile(dataDir string) {
	if term.IsTerminal(int(os.Stdout.Fd())) {
		return
	}
	file, err := openLog(logDir(dataDir))
	if err != nil {
		log.Printf("open log file: %v", err)
		return
	}
	logOutput = file
	log.SetOutput(file)
}

func openLog(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "tandemesh.log")
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogSize {
		// Windows does not rename over an existing file.
		_ = os.Remove(path + ".1")
		// On failure the old file simply grows on.
		_ = os.Rename(path, path+".1")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

func (c *updateController) openLogs(w http.ResponseWriter) {
	dir := logDir(dataDirPath())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	c.mu.Lock()
	app := c.app
	c.mu.Unlock()
	if app == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "app is starting"})
		return
	}
	if err := app.Env.OpenFileManager(dir, false); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"opened": true})
}
