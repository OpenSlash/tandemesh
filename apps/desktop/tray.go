package main

import (
	_ "embed"
	"log"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The brand fin. macOS takes a black template image and tints it for the
// menu bar; other platforms show the full-colour app tile.
var (
	//go:embed trayicons/tray-template.png
	trayTemplateIcon []byte
	//go:embed trayicons/tray.png
	trayIcon []byte
)

func installTray(app *application.App, window application.Window, updates *updateController) {
	tray := app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(trayTemplateIcon)
	} else {
		tray.SetIcon(trayIcon)
	}
	tray.SetTooltip(productName)

	show := func() {
		window.Show()
		window.Focus()
	}
	// Closing the window keeps the app running in the tray.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		window.Hide()
		e.Cancel()
	})
	// Clicking the Dock icon brings a hidden window back.
	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		show()
	})

	menu := app.NewMenu()
	showItem := menu.Add(text("show")).OnClick(func(*application.Context) { show() })
	menu.Add(productName + " " + version).SetEnabled(false)
	checkItem := menu.Add(text("checkUpdates")).OnClick(func(*application.Context) {
		go checkForUpdates(app, window, updates, true)
	})
	autostartItem := menu.AddCheckbox(text("autostart"), isAutostartEnabled()).OnClick(func(ctx *application.Context) {
		enabled := ctx.ClickedMenuItem().Checked()
		if err := setAutostart(enabled); err != nil {
			log.Printf("autostart: %v", err)
			ctx.ClickedMenuItem().SetChecked(!enabled)
		}
	})
	autostartMu.Lock()
	onAutostart = func(enabled bool) { autostartItem.SetChecked(enabled) }
	autostartMu.Unlock()
	menu.AddSeparator()
	quitItem := menu.Add(text("quit")).OnClick(func(*application.Context) {
		app.Quit()
	})
	langMu.Lock()
	onLanguage = func() {
		showItem.SetLabel(text("show"))
		checkItem.SetLabel(text("checkUpdates"))
		autostartItem.SetLabel(text("autostart"))
		quitItem.SetLabel(text("quit"))
		menu.Update()
	}
	langMu.Unlock()
	// No attached window: that is meant for small tray popovers and would
	// move the main window under the menu bar. A click opens the menu.
	tray.SetMenu(menu)
}
