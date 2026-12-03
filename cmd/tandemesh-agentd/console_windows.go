package main

import (
	"os"

	"golang.org/x/sys/windows"
)

var freeConsole = windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole")

// detachConsole closes the console window a logon task opens for agentd and
// points the process's standard error at the log, so a crash report (which
// the Go runtime writes to the OS handle, not os.Stderr) is kept.
func detachConsole(log *os.File) {
	_, _, _ = freeConsole.Call() // without a console there is nothing to free
	_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(log.Fd()))
	_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(log.Fd()))
}
