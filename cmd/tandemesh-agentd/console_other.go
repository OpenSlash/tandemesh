//go:build !windows

package main

import "os"

// detachConsole is Windows-only: services elsewhere start without a terminal
// and keep standard error themselves.
func detachConsole(*os.File) {}
