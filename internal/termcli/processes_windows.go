//go:build windows

package termcli

import (
	"context"
	"fmt"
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
	var all []process
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		all = append(all, process{pid: int(entry.ProcessID), parent: int(entry.ParentProcessID), foreground: true,
			args: []string{windows.UTF16ToString(entry.ExeFile[:])}})
	}
	p := newProcesses(all, func(int) ([]string, bool) { return nil, false })
	p.argv = argv
	return p, nil
}

func argv(pid int) []string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(h) //nolint:errcheck // closing a query handle
	// A string header and, behind it, up to 64 KiB of text it points to.
	buf := make([]uint64, (64<<10)/8+16)
	if windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)*8), nil) != nil {
		return nil
	}
	args, err := windows.DecomposeCommandLine((*windows.NTUnicodeString)(unsafe.Pointer(&buf[0])).String())
	if err != nil {
		return nil
	}
	return args
}
