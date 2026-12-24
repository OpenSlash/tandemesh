package sandbox

import "os/exec"

// OwnGroup does nothing: Supported refuses Windows.
func OwnGroup(*exec.Cmd) {}

// KillGroup ends the command.
func KillGroup(cmd *exec.Cmd) error { return cmd.Process.Kill() }
