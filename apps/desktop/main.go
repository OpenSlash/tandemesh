package main

import (
	"context"
	"fmt"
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
	startLogFile(dataDirPath())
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
	webURL := os.Getenv("TANDEMESH_WEB_URL")
	updates := &updateController{}
	var boot *startup
	var startErr error
	var news *alerts
	system := newSystemAlerts()
	if webURL == "" {
		fixed := os.Getenv("TANDEMESH_PLANE_URL")
		if fixed == "" && (os.Getenv("TANDEMESH_MANAGE_PLANE") == "0" || findPlaneBinary() == "") {
			fixed = "http://127.0.0.1:8080"
		}
		// Added first, so it runs last: after agentd has let go of them.
		cleanups = append(cleanups, func() { stopTerminalsOnQuit(dataDirPath()) })
		rt := newPlaneRuntime(dataDirPath(), planeSecrets{}, fixed)
		cleanups = append(cleanups, rt.stop)
		desktop := http.NewServeMux()
		desktop.Handle("/desktop/plane", rt)
		desktop.Handle("/desktop/plane/", rt)
		shared := newSharedWorkspaces(dataDirPath())
		desktop.Handle("/desktop/shared", shared)
		desktop.Handle("/desktop/shared/", shared)
		news = newAlerts(dataDirPath(), rt, system)
		desktop.Handle("/desktop/alerts", news)
		desktop.Handle("/desktop/", updates)
		boot = &startup{dataDir: dataDirPath(), run: func() error {
			// Asking the login shell takes a second, so it waits until here.
			inheritLoginShellPath()
			childEnv = os.Environ()
			return rt.start()
		}}
		var server *desktopServer
		addr, err := desktopAddr(dataDirPath())
		if err == nil {
			server, webURL, err = startDesktopServer(addr, rt, boot, desktopWebFS(), desktop)
		}
		if err != nil {
			log.Printf("start desktop server: %v", err)
			startErr = fmt.Errorf("start desktop server: %w", err)
		} else {
			cleanups = append(cleanups, func() { _ = server.server.Close() })
		}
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
		Services:   []application.Service{application.NewService(system)},
	})
	if runtime.GOOS == "darwin" {
		app.Menu.Set(appMenu(app))
	}
	updates.setApp(app)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		app.Quit()
	}()

	options := application.WebviewWindowOptions{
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
		BackgroundColour: windowBackground(dataDirPath()),
		URL:              webURL,
	}
	if startErr != nil {
		options.HTML = startupFailure(startErr)
	} else if boot != nil {
		boot.quit = app.Quit
		boot.launch()
	}
	window := app.Window.NewWithOptions(options)
	show := func() {
		window.UnMinimise()
		window.Show()
		window.Focus()
	}
	installTray(app, window, show, updates)
	if news != nil {
		system.onOpen(func(payload string) {
			show()
			if script := openScript(payload); script != "" {
				window.ExecJS(script)
			}
		})
		ctx, cancel := context.WithCancel(context.Background())
		cleanups = append(cleanups, cancel)
		go news.run(ctx, system.ready, window.IsFocused)
	}
	go runUpdateChecks(app, window, updates)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
