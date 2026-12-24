package sandbox

import "os/exec"

// OwnGroup does nothing: Supported refuses Windows.
func OwnGroup(*exec.Cmd) {}

// EndChildren does nothing: Supported refuses Windows.
func EndChildren() {}

// KillTree ends the command.
func KillTree(cmd *exec.Cmd) error { return cmd.Process.Kill() }
