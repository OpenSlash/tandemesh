//go:build !darwin && !windows

package termcli

import (
	"os"
	"strings"
)

func argv(pid int) []string {
	raw, err := os.ReadFile("/proc/" + itoa(pid) + "/cmdline")
	if err != nil || len(raw) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
}
