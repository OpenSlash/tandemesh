//go:build linux

package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/godbus/dbus/v5"
)

// watchSleep hears logind's PrepareForSleep. A delay inhibitor holds sleep
// back while agentd hands its runs back; without one (no permission) the
// notice still arrives, with less time.
func watchSleep(onSleep, onWake func()) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("%w: %v", errNoSleepNotice, err)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchObjectPath("/org/freedesktop/login1"),
		dbus.WithMatchInterface("org.freedesktop.login1.Manager"),
		dbus.WithMatchMember("PrepareForSleep"),
	); err != nil {
		conn.Close()
		return fmt.Errorf("%w: %v", errNoSleepNotice, err)
	}
	manager := conn.Object("org.freedesktop.login1", "/org/freedesktop/login1")
	inhibit := func() *os.File {
		var fd dbus.UnixFD
		err := manager.Call("org.freedesktop.login1.Manager.Inhibit", 0,
			"sleep", "Tandemesh", "Hand running agent runs back before sleep", "delay").Store(&fd)
		if err != nil {
			slog.Warn("take sleep delay lock; runs may not be handed back before sleep", "err", err)
			return nil
		}
		return os.NewFile(uintptr(fd), "logind-inhibit")
	}
	signals := make(chan *dbus.Signal, 4)
	conn.Signal(signals)
	lock := inhibit()
	go func() {
		for sig := range signals {
			if sig.Name != "org.freedesktop.login1.Manager.PrepareForSleep" || len(sig.Body) == 0 {
				continue
			}
			if start, _ := sig.Body[0].(bool); start {
				onSleep()
				if lock != nil {
					// Closing the lock lets the system sleep.
					lock.Close()
					lock = nil
				}
			} else {
				onWake()
				lock = inhibit()
			}
		}
	}()
	return nil
}
