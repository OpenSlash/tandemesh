package main

import (
	"os"
	"os/exec"
)

// restartSelf starts the replaced binary and exits: Windows has no exec,
// and a logon task does not restart a process that exits cleanly.
func restartSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
