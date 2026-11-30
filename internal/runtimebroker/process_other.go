//go:build !windows

package runtimebroker

import (
	"os/exec"
	"strconv"
	"strings"
)

type processInfo struct {
	PID     int
	Command string
}

func scanProviderProcesses() []processInfo {
	out, err := exec.Command("ps", "-eo", "pid=,args=").Output()
	if err != nil {
		return nil
	}
	var items []processInfo
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		command := strings.Join(fields[1:], " ")
		if !strings.Contains(command, "claude") && !strings.Contains(command, "codex") {
			continue
		}
		items = append(items, processInfo{PID: pid, Command: command})
	}
	return items
}
