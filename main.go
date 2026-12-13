// Command upca is the UPCA Cricket Summary desktop app (Wails v3).
//
// main builds the Kernel in Section 2.3 order — paths → logging → single
// instance → secret store → settings — registers the Wails services, and
// starts the unlock state machine on a goroutine once the app runs, so the
// window never waits on SQLite.
package main

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/upca/cricketsummary/internal/app"
	"github.com/upca/cricketsummary/internal/bindings"
	"github.com/upca/cricketsummary/internal/core"
	"github.com/upca/cricketsummary/internal/logging"
	"github.com/upca/cricketsummary/internal/platform"
	"github.com/upca/cricketsummary/internal/platform/secretstore"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Typed events for the generated bindings (Section 10.3).
	application.RegisterEvent[app.StartupEvent](app.EvStartup)
	application.RegisterEvent[app.AuthStateEvent](app.EvAuthState)
	application.RegisterEvent[app.DBHealthEvent](app.EvDBHealth)
	application.RegisterEvent[core.Change](app.EvDataChanged)
	application.RegisterEvent[app.NoticeEvent](app.EvNotice)
}

// kernelService starts the Kernel after the app is running and shuts it
// down cleanly (checkpoint, close, remove running.lock).
type kernelService struct{ k *app.Kernel }

func (s *kernelService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go s.k.Start(context.WithoutCancel(ctx))
	return nil
}

func (s *kernelService) ServiceShutdown() error {
	s.k.Shutdown()
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "upca:", err)
		os.Exit(1)
	}
}

func run() error {
	paths, err := platform.DefaultPaths()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(paths.Logs(), 0o700); err != nil {
		return err
	}
	level := slog.LevelInfo
	if strings.HasSuffix(app.Version, "-dev") {
		level = slog.LevelDebug
	}
	log, wailsLog, logCloser := logging.Setup(paths.Logs(), level)
	defer logCloser.Close()
	slog.SetDefault(log)
	log.Info("starting", "version", app.Version)

	settings, err := platform.LoadSettings(paths.Settings())
	if err != nil {
		log.Error("settings unreadable", "err", err)
		return err
	}
	kernel := app.NewKernel(paths, settings, secretstore.NewWindows(), log, nil)

	services := append([]application.Service{application.NewService(&kernelService{k: kernel})}, bindings.Services(kernel)...)

	var mainWindow *application.WebviewWindow
	wapp := application.New(application.Options{
		Name:         "UPCA Cricket Summary",
		Description:  "UPCA Cricket Summary by AP Sir",
		Services:     services,
		MarshalError: bindings.MarshalError,
		Assets:       application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Logger:       wailsLog, // WARN only: never log binding arguments or results
		LogLevel:     slog.LevelWarn,
		// One process per Windows user (DA13): a second launch focuses the first window.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.upca.cricketsummary",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if mainWindow != nil {
					mainWindow.Restore()
					mainWindow.Show()
					mainWindow.Focus()
				}
			},
		},
	})
	kernel.SetEmitter(app.EmitterFunc(func(name string, data any) { wapp.Event.Emit(name, data) }))

	opts := application.WebviewWindowOptions{
		Name:             "main",
		Title:            "UPCA Cricket Summary",
		Width:            1280,
		Height:           800,
		MinWidth:         1024,
		MinHeight:        700,
		BackgroundColour: application.NewRGB(248, 249, 250),
		URL:              "/",
	}
	if wp := settings.Get().Window; wp != nil && wp.Width >= 1024 && wp.Height >= 700 {
		opts.Width, opts.Height = wp.Width, wp.Height
		opts.InitialPosition, opts.X, opts.Y = application.WindowXY, wp.X, wp.Y
	}
	mainWindow = wapp.Window.NewWithOptions(opts)
	if wp := settings.Get().Window; wp != nil && wp.Maximised {
		mainWindow.Maximise()
	}
	// Remember size and position (global settings, written atomically).
	mainWindow.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		w, h := mainWindow.Size()
		x, y := mainWindow.Position()
		max := mainWindow.IsMaximised()
		if err := settings.Update(func(g *platform.GlobalSettings) {
			if max && g.Window != nil {
				g.Window.Maximised = true
				return
			}
			g.Window = &platform.WindowPlacement{X: x, Y: y, Width: w, Height: h, Maximised: max}
		}); err != nil {
			log.Warn("window placement not saved", "err", err)
		}
	})

	return wapp.Run()
}
