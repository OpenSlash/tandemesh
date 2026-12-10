package main

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func main() {
	lock, err := acquireSingleInstance()
	if err != nil {
		return
	}
	defer lock.Close()
	inheritLoginShellPath()

	// Cocoa ends the process from its own terminate path, so deferred calls in
	// main never run on Cmd+Q. Every exit path goes through shutdown instead,
	// or plane and agentd outlive the app.
	var cleanups []func()
	var once sync.Once
	shutdown := func() {
		once.Do(func() {
			for i := len(cleanups) - 1; i >= 0; i-- {
				cleanups[i]()
			}
		})
	}
	defer shutdown()
	fatal := func(format string, args ...any) {
		shutdown()
		log.Fatalf(format, args...)
	}

	webURL := os.Getenv("TANDEMESH_WEB_URL")
	var server *desktopServer
	updates := &updateController{}
	if webURL == "" {
		fixed := os.Getenv("TANDEMESH_PLANE_URL")
		if fixed == "" && (os.Getenv("TANDEMESH_MANAGE_PLANE") == "0" || findPlaneBinary() == "") {
			fixed = "http://127.0.0.1:8080"
		}
		secrets, err := loadPlaneSecrets(dataDirPath())
		if err != nil {
			fatal("load plane secrets: %v", err)
		}
		// Added first, so it runs last: after agentd has let go of them.
		cleanups = append(cleanups, func() { stopTerminalsOnQuit(dataDirPath()) })
		rt := newPlaneRuntime(dataDirPath(), secrets, fixed)
		if err := rt.start(); err != nil {
			fatal("start plane: %v", err)
		}
		cleanups = append(cleanups, rt.stop)
		desktop := http.NewServeMux()
		desktop.Handle("/desktop/plane", rt)
		desktop.Handle("/desktop/plane/", rt)
		desktop.Handle("/desktop/", updates)
		addr, err := desktopAddr(dataDirPath())
		if err != nil {
			fatal("pick desktop port: %v", err)
		}
		server, webURL, err = startDesktopServer(addr, rt, desktopWebFS(), desktop)
		if err != nil {
			fatal("start desktop server: %v", err)
		}
		cleanups = append(cleanups, func() { _ = server.server.Close() })
	}

	app := application.New(application.Options{
		Name:        productName,
		Description: "Local-first agent execution plane",
		// The app lives in the tray; hiding or closing the window must not
		// quit it. Quit comes from the tray menu or Cmd+Q.
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		OnShutdown: shutdown,
	})
	if runtime.GOOS == "darwin" {
		app.Menu.Set(appMenu())
	}
	updates.setApp(app)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		app.Quit()
	}()

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     productName,
		Width:     1440,
		Height:    900,
		MinWidth:  960,
		MinHeight: 640,
		// Windows draws its own caption buttons in the web topbar; macOS keeps
		// the native traffic lights on the left over a transparent title bar.
		Frameless: runtime.GOOS != "darwin",
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBar{
				AppearsTransparent:   true,
				HideTitle:            true,
				FullSizeContent:      true,
				UseToolbar:           true,
				HideToolbarSeparator: true,
				ToolbarStyle:         application.MacToolbarStyleUnifiedCompact,
			},
		},
		Windows: application.WindowsWindow{
			NonClientRegionSupport: true,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              webURL,
	})
	installTray(app, window)
	go runUpdateChecks(app)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
