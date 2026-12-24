//go:build !windows

package sandbox

import (
	"os/exec"
	"syscall"
)

// OwnGroup starts cmd in a process group of its own, so KillGroup ends what
// it started as well: ending the wrapper alone leaves the program running.
func OwnGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error { return KillGroup(cmd) }
}

// KillGroup ends a command started with OwnGroup and its children.
func KillGroup(cmd *exec.Cmd) error {
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
