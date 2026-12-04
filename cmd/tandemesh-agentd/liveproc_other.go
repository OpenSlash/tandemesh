//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// isolateProcess gives a session its own process group, so killing it also
// ends the agent it started.
func isolateProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessTree ends a session with its agent: Codex runs app-server as a
// descendant, and a survivor would keep the thread locked.
func killProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
