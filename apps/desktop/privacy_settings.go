package main

import (
	"net/http"
	"os/exec"
	"runtime"
)

// filesAndFoldersPane is the macOS privacy pane where a user lets the app
// read Desktop, Documents, Downloads and removable volumes.
const filesAndFoldersPane = "x-apple.systempreferences:com.apple.preference.security?Privacy_FilesAndFolders"

// openPrivacySettings shows that pane, for when macOS has blocked a folder.
func openPrivacySettings(w http.ResponseWriter) {
	if runtime.GOOS != "darwin" {
		http.NotFound(w, nil)
		return
	}
	if err := exec.Command("open", filesAndFoldersPane).Start(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"opened": true})
}
