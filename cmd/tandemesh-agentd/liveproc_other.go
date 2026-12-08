//go:build !windows

package main

import (
	"os"
	"os/exec"
	"os/signal"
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

// endProcessGroup ends what is left of the process group this session leads
// (agentd starts it as a group leader): the agent's own children, which do
// not always exit with it. A session started by hand from a shell is not a
// leader of its own group, and its group is left alone.
func endProcessGroup() {
	pgid := syscall.Getpgrp()
	if pgid != os.Getpid() {
		return
	}
	signal.Ignore(syscall.SIGTERM)
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
}
