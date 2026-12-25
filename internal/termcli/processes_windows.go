//go:build windows

package termcli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

func itoa(n int) string { return strconv.Itoa(n) }

// Running lists the processes of this machine. Windows tells neither which
// one holds a terminal's keyboard nor, cheaply, what each has open.
func Running(context.Context) (*Processes, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	defer windows.CloseHandle(snap) //nolint:errcheck // closing a snapshot handle
	sessions := ""
	if home, err := os.UserHomeDir(); err == nil {
		sessions = filepath.Join(home, ".claude", "sessions")
	}
	var all []process
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		pid, name := int(entry.ProcessID), windows.UTF16ToString(entry.ExeFile[:])
		// Claude Code installed through npm runs as node.
		if program(name) == "node" {
			if _, err := os.Stat(filepath.Join(sessions, itoa(pid)+".json")); err == nil {
				name = "claude"
			}
		}
		all = append(all, process{pid: pid, parent: int(entry.ParentProcessID), foreground: true, args: []string{name}})
	}
	return newProcesses(all, func(int) ([]string, bool) { return nil, false }), nil
}
