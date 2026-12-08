package main

import (
	"os/exec"
	"strconv"
	"syscall"
)

// isolateProcess keeps a console program from opening a window: agentd has
// no console of its own to share.
func isolateProcess(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// killProcessTree ends a session with its agent: Codex runs app-server as a
// descendant, and a survivor would keep the thread locked.
func killProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	isolateProcess(kill)
	_ = kill.Run()
}

// endProcessGroup has nothing to do on Windows: the bridge ends the agent's
// whole tree with taskkill /T.
func endProcessGroup() {}
