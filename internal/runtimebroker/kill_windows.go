//go:build windows

package runtimebroker

import (
	"os/exec"
	"strconv"
)

func killNativeProcess(pid int) error {
	return exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).Run()
}
