//go:build !windows

package main

// detachConsole is Windows-only: services elsewhere start without a terminal.
func detachConsole() {}
