package sandbox

import "os/exec"

// OwnGroup does nothing: Supported refuses Windows.
func OwnGroup(*exec.Cmd) {}

// KillTree ends the command.
func KillTree(cmd *exec.Cmd) error { return cmd.Process.Kill() }
