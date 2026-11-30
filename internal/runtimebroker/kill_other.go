//go:build !windows

package runtimebroker

import (
	"os"
	"syscall"
)

func killNativeProcess(pid int) error {
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return process.Signal(syscall.SIGTERM)
}
