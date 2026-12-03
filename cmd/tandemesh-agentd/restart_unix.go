//go:build !windows

package main

import (
	"os"
	"syscall"
)

// restartSelf runs the replaced binary in this process, so the service
// manager sees the same process carry on.
func restartSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, os.Args, os.Environ())
}
