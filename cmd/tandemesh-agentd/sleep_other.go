//go:build !(darwin && cgo) && !windows && !linux

package main

func watchSleep(onSleep, onWake func()) error { return errNoSleepNotice }
