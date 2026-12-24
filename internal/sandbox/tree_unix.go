//go:build !windows

package sandbox

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// OwnGroup starts cmd in a process group of its own and makes cancelling it
// end all it started: ending the wrapper alone leaves the program running.
func OwnGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error { return KillTree(cmd) }
}

// KillTree ends a command started with OwnGroup and its descendants; agents
// give the commands they run groups of their own. One that detached itself
// is not found. It stays inside the walls, and without the network, whose
// only way out ended with the wrapper.
func KillTree(cmd *exec.Cmd) error {
	pids := descendants(cmd.Process.Pid)
	err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGKILL) // most ended with the group
	}
	return err
}

// EndChildren ends all this process started, and what that started.
func EndChildren() {
	for _, pid := range descendants(os.Getpid()) {
		_ = syscall.Kill(pid, syscall.SIGKILL) // the listing itself is gone
	}
}

func descendants(root int) []int {
	children := map[int][]int{}
	// Without the list a group still ends.
	out, _ := exec.Command("ps", "-axo", "pid=,ppid=").Output()
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		parent, err2 := strconv.Atoi(fields[1])
		if err1 == nil && err2 == nil {
			children[parent] = append(children[parent], pid)
		}
	}
	found := children[root]
	for i := 0; i < len(found); i++ {
		found = append(found, children[found[i]]...)
	}
	return found
}
