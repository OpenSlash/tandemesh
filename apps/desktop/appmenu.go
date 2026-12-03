package main

import "github.com/wailsapp/wails/v3/pkg/application"

// appMenu is the macOS menu bar: Wails's default without its View menu,
// whose Reload (Cmd+R), Force Reload, zoom and developer tools are browser
// controls that reset or expose the app. Edit stays: Cmd+C, Cmd+V, Cmd+A
// and Cmd+Z work through it. Windows needs no menu: WebView2's browser
// accelerator keys are already off.
func appMenu() *application.Menu {
	menu := application.NewMenu()
	menu.AddRole(application.AppMenu)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	return menu
}
