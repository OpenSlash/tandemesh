//go:build !windows

package main

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Windows keeps its own registry value, which installed apps already use.

func isAutostartEnabled() bool {
	app := application.Get()
	if app == nil {
		return false
	}
	enabled, err := app.Autostart.IsEnabled()
	return err == nil && enabled
}

func setAutostart(enabled bool) error {
	app := application.Get()
	if app == nil {
		return errors.New("app is starting")
	}
	if enabled {
		return app.Autostart.Enable()
	}
	return app.Autostart.Disable()
}
