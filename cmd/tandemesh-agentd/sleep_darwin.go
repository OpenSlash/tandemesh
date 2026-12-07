//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/pwr_mgt/IOPMLib.h>
#include <IOKit/IOMessage.h>

extern void goPowerEvent(int kind, long id);

static void powerCallback(void *refcon, io_service_t service, natural_t msg, void *arg) {
	int kind = 0;
	switch (msg) {
	case kIOMessageCanSystemSleep: kind = 1; break;
	case kIOMessageSystemWillSleep: kind = 2; break;
	case kIOMessageSystemHasPoweredOn: kind = 3; break;
	}
	goPowerEvent(kind, (long)arg);
}

// registerPower subscribes the calling thread's run loop to power events.
static io_connect_t registerPower(void) {
	IONotificationPortRef port;
	io_object_t notifier;
	io_connect_t root = IORegisterForSystemPower(NULL, &port, powerCallback, &notifier);
	if (root != MACH_PORT_NULL) {
		CFRunLoopAddSource(CFRunLoopGetCurrent(), IONotificationPortGetRunLoopSource(port), kCFRunLoopCommonModes);
	}
	return root;
}
*/
import "C"

import (
	"errors"
	"runtime"
)

var power struct {
	root            C.io_connect_t
	onSleep, onWake func()
}

//export goPowerEvent
func goPowerEvent(kind C.int, id C.long) {
	switch kind {
	case 1: // idle sleep may go ahead; runs are handed back when it does
		C.IOAllowPowerChange(power.root, id)
	case 2: // sleep waits until this returns, up to 30 seconds
		power.onSleep()
		C.IOAllowPowerChange(power.root, id)
	case 3:
		power.onWake()
	}
}

// watchSleep hears the IOKit sleep notice, which, unlike the NSWorkspace
// one, holds sleep back until agentd has handed its runs back.
func watchSleep(onSleep, onWake func()) error {
	power.onSleep, power.onWake = onSleep, onWake
	errc := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		root := C.registerPower()
		if root == C.MACH_PORT_NULL {
			errc <- errors.New("IORegisterForSystemPower failed")
			return
		}
		power.root = root
		errc <- nil
		C.CFRunLoopRun()
	}()
	return <-errc
}
