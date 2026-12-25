package main

import "github.com/wailsapp/wails/v3/pkg/application"

// appMenu is the macOS menu bar: Wails's default without its View menu,
// whose Reload (Cmd+R), Force Reload, zoom and developer tools are browser
// controls that reset or expose the app. Edit stays: Cmd+C, Cmd+V, Cmd+A
// and Cmd+Z work through it. Windows needs no menu: WebView2's browser
// accelerator keys are already off.
func appMenu(app *application.App) *application.Menu {
	menu := application.NewMenu()
	menu.AddRole(application.AppMenu)
	// The Quit role ends the app without a word to it, whatever its OnClick;
	// Dock's Quit and logging out still do, and leave terminals running.
	if item := menu.FindByRole(application.Quit); item != nil {
		label := item.Label()
		menu.ItemAt(0).GetSubmenu().RemoveMenuItem(item)
		menu.ItemAt(0).GetSubmenu().Add(label).SetAccelerator("CmdOrCtrl+q").
			OnClick(func(*application.Context) { quit(app) })
	}
	menu.AddRole(application.EditMenu)
	// A development build keeps View so Cmd+R picks up a rebuilt web UI;
	// release builds are stamped with their version and leave it out.
	if version == "dev" {
		menu.AddRole(application.ViewMenu)
	}
	menu.AddRole(application.WindowMenu)
	return menu
}
