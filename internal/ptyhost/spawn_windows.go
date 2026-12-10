package ptyhost

import (
	"os/exec"
	"syscall"
)

const (
	detachedProcess        = 0x00000008
	createNewProcessGroup  = 0x00000200
	createBreakawayFromJob = 0x01000000
	createNoWindow         = 0x08000000
)

// startDetached starts cmd without a console and outside agentd's process
// group. The desktop app runs agentd in a job that ends with it; the host
// breaks away from that job where the job allows, and runs inside it where
// it does not.
func startDetached(cmd *exec.Cmd) (*exec.Cmd, error) {
	flags := uint32(detachedProcess | createNewProcessGroup | createNoWindow)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags | createBreakawayFromJob}
	if err := cmd.Start(); err == nil {
		return cmd, nil
	}
	retry := exec.Command(cmd.Path, cmd.Args[1:]...)
	retry.Stdin, retry.Stdout, retry.Stderr = cmd.Stdin, cmd.Stdout, cmd.Stderr
	retry.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
	if err := retry.Start(); err != nil {
		return nil, err
	}
	return retry, nil
}
