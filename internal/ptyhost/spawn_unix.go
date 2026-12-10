//go:build !windows

package ptyhost

import (
	"os/exec"
	"syscall"
)

// startDetached starts cmd in its own session, so it keeps running when
// agentd, its terminal or its process group goes away.
func startDetached(cmd *exec.Cmd) (*exec.Cmd, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd, cmd.Start()
}
