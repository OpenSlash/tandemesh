package main

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	freeConsole      = kernel32.NewProc("FreeConsole")
	getConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	getConsoleProcs  = kernel32.NewProc("GetConsoleProcessList")
	showWindow       = user32.NewProc("ShowWindow")
	isWindowVisible  = user32.NewProc("IsWindowVisible")
)

// detachConsole hides the console window a logon task opens for agentd and
// points the process's standard error at the log, so a crash report (which
// the Go runtime writes to the OS handle, not os.Stderr) is kept.
//
// The console is hidden rather than freed: git, agent probes and a restart
// after an upgrade are console programs too, and each would open a window of
// its own if agentd had no console to share. Only when the window cannot be
// hidden (a Windows Terminal tab) is it freed.
func detachConsole(log *os.File) {
	_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(log.Fd()))
	_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(log.Fd()))
	hwnd, _, _ := getConsoleWindow.Call()
	if hwnd == 0 {
		return // no console, or one without a window already
	}
	// A console shared with other processes is a terminal someone runs agentd
	// in; leave it on screen and just let go of it.
	var procs [2]uint32
	if n, _, _ := getConsoleProcs.Call(uintptr(unsafe.Pointer(&procs[0])), 2); n != 1 {
		_, _, _ = freeConsole.Call()
		return
	}
	const swHide = 0
	_, _, _ = showWindow.Call(hwnd, swHide)
	if visible, _, _ := isWindowVisible.Call(hwnd); visible != 0 {
		_, _, _ = freeConsole.Call()
	}
}
