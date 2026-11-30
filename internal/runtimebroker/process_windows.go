//go:build windows

package runtimebroker

import (
	"encoding/json"
	"os/exec"
	"strings"
)

type processInfo struct {
	PID     int    `json:"processId"`
	Command string `json:"commandLine"`
}

func scanProviderProcesses() []processInfo {
	script := `Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -match 'claude|codex' } | Select-Object ProcessId,CommandLine | ConvertTo-Json -Compress`
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	trimmed := strings.TrimSpace(string(out))
	if strings.HasPrefix(trimmed, "{") {
		var one processInfo
		if json.Unmarshal([]byte(trimmed), &one) == nil {
			return []processInfo{one}
		}
		return nil
	}
	var items []processInfo
	if json.Unmarshal([]byte(trimmed), &items) != nil {
		return nil
	}
	return items
}
