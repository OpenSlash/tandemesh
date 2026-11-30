//go:build windows

package api

import (
	"os/exec"
	"strconv"
)

// killProcessTree terminates a spawned host and its provider children.
// Codex app-server runs as a descendant process, so killing only the live host
// leaves a writer behind and blocks the next resume with E_LOCKED.
func killProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
}
