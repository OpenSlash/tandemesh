package main

import "golang.org/x/sys/windows"

var freeConsole = windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole")

// detachConsole closes the console window a logon task opens for agentd;
// with a log file it shows nothing worth keeping.
func detachConsole() {
	_, _, _ = freeConsole.Call() // without a console there is nothing to free
}
