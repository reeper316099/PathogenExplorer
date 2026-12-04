// Command pathogenexplorer is the Wails entry point: it builds the cache, network layer and
// settings, binds the single AppService, creates the main window and the app menu, then runs.
package main

import (
	"embed"
	"errors"
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/reeper316099/pathogenexplorer/internal/builtin"
	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/library"
	"github.com/reeper316099/pathogenexplorer/internal/livecheck"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/opener"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/resolve"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/settings"
	"github.com/reeper316099/pathogenexplorer/internal/version"
)

// assets is the built frontend (ui/dist, written by Vite), embedded so the webview never loads remote code.
//
//go:embed all:ui/dist
var assets embed.FS

// cacheMaxBytes caps the on-disk response cache (LRU eviction above this).
const cacheMaxBytes = 200 << 20

// Event names shared with the frontend. Registering them lets Wails generate typed TS helpers.
const (
	EventNetRetry    = "net:retry"    // a request is waiting before a retry (status bar message)
	EventMenuCommand = "menu:command" // a menu item the frontend handles (theme toggle, about, …)
)

// NetRetryEvent is sent when the network layer waits before retrying a host.
type NetRetryEvent struct {
	Host   string `json:"host"`
	Reason string `json:"reason"`
	WaitMs int64  `json:"waitMs"`
}

// init registers event payload types for the binding generator.
func init() {
	application.RegisterEvent[NetRetryEvent](EventNetRetry)
	application.RegisterEvent[string](EventMenuCommand)
}

// main wires everything together and runs the app; any setup failure is fatal with a clear message.
func main() {
	settingsPath, err := settings.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}
	store, recovered, err := settings.Open(settingsPath)
	if err != nil {
		log.Fatal(err)
	}
	if recovered {
		log.Printf("settings file was corrupt; moved aside and reset to defaults")
	}
	cacheDir, err := cache.DefaultDir()
	if err != nil {
		log.Fatal(err)
	}
	respCache, err := cache.Open(cacheDir, cacheMaxBytes, nil)
	if err != nil {
		log.Fatal(err)
	}

	var app *application.App
	netClient := netlayer.New(netlayer.Options{
		UserAgent: version.UserAgent(),
		Observer: func(e netlayer.Event) {
			if app != nil {
				app.Event.Emit(EventNetRetry, NetRetryEvent{Host: e.Host, Reason: string(e.Reason), WaitMs: e.Wait.Milliseconds()})
			}
		},
	})
	fetcher := fetch.New(netClient, respCache)
	sd, err := seed.Load(seedJSON)
	if err != nil {
		log.Fatalf("bundled seed list is invalid: %v", err)
	}
	libPath, err := library.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}
	lib, libRecovered, err := library.Open(libPath, nil)
	if err != nil {
		log.Fatal(err)
	}
	if libRecovered {
		log.Printf("library file was corrupt; moved aside and reset")
	}
	diagPath, err := diag.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}
	builder := profile.NewBuilder(fetcher, diag.New(diagPath), sd)

	pack, err := builtin.Load(builtinData)
	if err != nil {
		log.Fatalf("built-in data is invalid: %v", err)
	}
	checksDir, err := livecheck.DefaultDir()
	if err != nil {
		log.Fatal(err)
	}

	app = application.New(application.Options{
		Name:        version.Name,
		Description: "Educational desktop reference for infectious organisms",
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	var mainWindow *application.WebviewWindow
	saveFile := func(defaultName, filterLabel, pattern string) (string, error) {
		d := app.Dialog.SaveFile().SetFilename(defaultName).AddFilter(filterLabel, pattern).CanCreateDirectories(true)
		if mainWindow != nil {
			d = d.AttachToWindow(mainWindow)
		}
		return d.PromptForSingleSelection()
	}
	printWindow := func() error {
		if mainWindow == nil {
			return errors.New("window not ready")
		}
		return mainWindow.Print()
	}
	svc, err := newAppService(fetcher, respCache, store, lib, opener.New(app.Browser.OpenURL), builder, sd, saveFile, printWindow)
	if err != nil {
		log.Fatal(err)
	}
	svc.pack, svc.checks = pack, livecheck.NewStore(checksDir)
	svc.resolver = resolve.New(builder.Tax, sd).Offline(pack.Has)
	app.RegisterService(application.NewService(svc))

	opts := windowOptions(store.Get().Window)
	win := app.Window.NewWithOptions(opts)
	mainWindow = win
	// Size() reports the outer frame (including the title bar) while the options set the content
	// size. Measure the difference once, when the frontend runtime reports ready, and subtract it
	// when saving; otherwise the window would grow by the title-bar height on every launch.
	frame := &frameOffset{}
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		w, h := win.Size()
		frame.set(w-opts.Width, h-opts.Height)
		log.Printf("frontend runtime ready (window %dx%d)", w, h)
	})
	// Save geometry shortly after the user stops moving or resizing (quitting the app does not
	// always fire WindowClosing, so saving only on close would lose it), and once more on close.
	saver := newDebouncer(500*time.Millisecond, func() { saveWindow(store, win, frame) })
	win.OnWindowEvent(events.Common.WindowDidResize, func(*application.WindowEvent) { saver.trigger() })
	win.OnWindowEvent(events.Common.WindowDidMove, func(*application.WindowEvent) { saver.trigger() })
	win.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		saver.stop()
		saveWindow(store, win, frame)
	})
	app.Menu.Set(buildMenu(app, win, svc))

	if err := app.Run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

// windowOptions builds the main window, restoring saved geometry when it is valid.
func windowOptions(w settings.Window) application.WebviewWindowOptions {
	opts := application.WebviewWindowOptions{
		Name:             "main",
		Title:            version.Name,
		Width:            w.Width,
		Height:           w.Height,
		MinWidth:         settings.MinWidth,
		MinHeight:        settings.MinHeight,
		BackgroundColour: application.NewRGB(11, 79, 108),
		URL:              "/",
		// The app has its own context menus (none in v1); the browser default menu offers
		// "Reload" and "Inspect", which do not belong in a shipped desktop app.
		DefaultContextMenuDisabled: true,
	}
	if w.Saved {
		opts.InitialPosition = application.WindowXY
		opts.X, opts.Y = w.X, w.Y
	} else {
		opts.InitialPosition = application.WindowCentered
	}
	if w.Maximised {
		opts.StartState = application.WindowStateMaximised
	}
	return opts
}

// saveWindow records the window's content size and position so the next launch can restore it.
func saveWindow(store *settings.Store, win *application.WebviewWindow, frame *frameOffset) {
	width, height := win.Size()
	dw, dh, ok := frame.get()
	if !ok {
		return // not measured yet (window still opening): nothing reliable to save
	}
	x, y := win.Position()
	geom := settings.Window{X: x, Y: y, Width: width - dw, Height: height - dh, Maximised: win.IsMaximised()}
	if err := store.SetWindow(geom); err != nil {
		log.Printf("save window geometry: %v", err)
	}
}

// buildMenu creates File / View / Help menus. Items the frontend owns (theme, About, Data
// sources, Export) emit a menu:command event; zoom and Clear cache are handled in Go.
func buildMenu(app *application.App, win *application.WebviewWindow, svc *AppService) *application.Menu {
	m := app.NewMenu()
	if isMac() {
		m.AddRole(application.AppMenu)
	}
	send := func(cmd string) func(*application.Context) {
		return func(*application.Context) { app.Event.Emit(EventMenuCommand, cmd) }
	}

	file := m.AddSubmenu("File")
	file.Add("Export…").SetAccelerator("CmdOrCtrl+E").OnClick(send("export"))
	file.AddSeparator()
	file.Add("Quit").SetAccelerator("CmdOrCtrl+Q").OnClick(func(*application.Context) { app.Quit() })

	m.AddRole(application.EditMenu) // copy/paste in the search box

	view := m.AddSubmenu("View")
	view.Add("Focus search").SetAccelerator("CmdOrCtrl+K").OnClick(send("focus-search"))
	view.Add("Toggle dark mode").SetAccelerator("CmdOrCtrl+D").OnClick(send("toggle-theme"))
	view.AddSeparator()
	view.Add("Zoom in").SetAccelerator("CmdOrCtrl+=").OnClick(func(*application.Context) { win.ZoomIn() })
	view.Add("Zoom out").SetAccelerator("CmdOrCtrl+-").OnClick(func(*application.Context) { win.ZoomOut() })
	view.Add("Actual size").SetAccelerator("CmdOrCtrl+0").OnClick(func(*application.Context) { win.ZoomReset() })

	help := m.AddSubmenu("Help")
	help.Add("About PathogenExplorer").OnClick(send("about"))
	help.Add("Data sources and licences").OnClick(send("data-sources"))
	help.AddSeparator()
	help.Add("Clear cache").OnClick(func(*application.Context) {
		if err := svc.ClearCache(); err != nil {
			log.Printf("clear cache: %v", err)
			app.Event.Emit(EventMenuCommand, "cache-clear-failed")
			return
		}
		app.Event.Emit(EventMenuCommand, "cache-cleared")
	})
	help.Add("Source code on GitHub").OnClick(func(*application.Context) {
		if err := svc.OpenExternal(repoURL); err != nil {
			log.Printf("open repo: %v", err)
		}
	})
	return m
}

// repoURL is the public source repository (opened only through the allowlisted opener).
const repoURL = "https://github.com/reeper316099/PathogenExplorer"

// isMac reports whether the app menu role should be added (macOS convention).
func isMac() bool { return runtime.GOOS == "darwin" }

// debouncer runs fn once, delay after the last trigger; used so a window drag that fires
// hundreds of move events causes a single settings write.
type debouncer struct {
	mu    sync.Mutex
	delay time.Duration
	fn    func()
	timer *time.Timer
}

// newDebouncer creates a debouncer for fn.
func newDebouncer(delay time.Duration, fn func()) *debouncer {
	return &debouncer{delay: delay, fn: fn}
}

// trigger (re)starts the countdown.
func (d *debouncer) trigger() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.timer != nil {
		d.timer.Stop()
	}
	d.timer = time.AfterFunc(d.delay, d.fn)
}

// stop cancels a pending run.
func (d *debouncer) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.timer != nil {
		d.timer.Stop()
	}
}

// frameOffset remembers how much bigger the window frame is than its content area.
type frameOffset struct {
	mu     sync.Mutex
	dw, dh int
	ok     bool
}

// set records the offset the first time it is measured.
func (f *frameOffset) set(dw, dh int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.ok {
		f.dw, f.dh, f.ok = dw, dh, true
	}
}

// get returns the offset and whether it has been measured.
func (f *frameOffset) get() (int, int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dw, f.dh, f.ok
}
