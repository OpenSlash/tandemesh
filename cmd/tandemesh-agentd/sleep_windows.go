//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	deviceNotifyCallback  = 2
	pbtAPMSuspend         = 0x4
	pbtAPMResumeAutomatic = 0x12
)

var procPowerRegister = windows.NewLazySystemDLL("powrprof.dll").NewProc("PowerRegisterSuspendResumeNotification")

// sleepSubscription stays referenced for the life of the process: Windows
// keeps its address.
var sleepSubscription struct {
	callback, context uintptr
}

// watchSleep hears PBT_APMSUSPEND, which works without a window, so agentd
// can hear it as a service too.
func watchSleep(onSleep, onWake func()) error {
	if err := procPowerRegister.Find(); err != nil {
		return errNoSleepNotice
	}
	sleepSubscription.callback = syscall.NewCallback(func(_, typ, _ uintptr) uintptr {
		switch typ {
		case pbtAPMSuspend:
			onSleep()
		case pbtAPMResumeAutomatic: // sent on every resume, user present or not
			onWake()
		}
		return 0
	})
	var handle uintptr
	r, _, _ := procPowerRegister.Call(deviceNotifyCallback, uintptr(unsafe.Pointer(&sleepSubscription)), uintptr(unsafe.Pointer(&handle)))
	if r != 0 {
		return fmt.Errorf("PowerRegisterSuspendResumeNotification: %w", syscall.Errno(r))
	}
	return nil
}
