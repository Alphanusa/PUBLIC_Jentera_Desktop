// Jentera for the desktop. It opens in the Local workspace, which needs no server and no
// login, and connects to any number of Jentera servers as separate workspaces.
package main

import (
	"embed"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/alphanusa/public_jentera_desktop/secret"
	"github.com/alphanusa/public_jentera_desktop/shell"
	"github.com/alphanusa/public_jentera_desktop/workspace"
)

var (
	//go:embed all:frontend/build
	screens embed.FS
	//go:embed all:ui/dist
	bar embed.FS
	//go:embed build/icon.png
	icon []byte

	// version is set by the build.
	version = "dev"
)

// hiddenFlag starts in the tray only, as when the computer turns on.
const hiddenFlag = "--hidden"

func main() {
	if err := run(); err != nil {
		slog.Error("Jentera stopped", "error", err)
		fatal(err)
	}
}

func run() error {
	dir, err := dataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	logFile, err := openLog(filepath.Join(dir, "jentera.log"))
	if err != nil {
		return err
	}
	defer func() { _ = logFile.Close() }()
	log := slog.New(slog.NewTextHandler(io.MultiWriter(logFile, os.Stderr), nil))
	slog.SetDefault(log)

	desktop := &desktop{}
	app := application.New(application.Options{
		Name:     "Jentera",
		Icon:     icon,
		Logger:   log,
		Services: []application.Service{application.NewService(&notifier{log: log})},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "alphanusa-jentera-desktop",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { desktop.ShowWindow() },
		},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WebviewUserDataPath:           filepath.Join(dir, "webview"),
			// For tests on a computer without the WebView2 Runtime.
			WebviewBrowserPath:    os.Getenv("JENTERA_WEBVIEW2"),
			AdditionalBrowserArgs: strings.Fields(os.Getenv("JENTERA_WEBVIEW2_ARGS")),
		},
		Linux: application.LinuxOptions{DisableQuitOnLastWindowClosed: true, ProgramName: "jentera"},
	})
	desktop.app = app

	store, err := workspace.Open(filepath.Join(dir, "workspace.json"))
	if err != nil {
		return err
	}
	device, _ := os.Hostname()
	name := "Jentera Desktop"
	if device != "" {
		name += " di " + device
	}
	running, err := shell.Start(shell.Options{
		Store: store, Secrets: secret.Keyring{Service: "Jentera"}, Native: desktop,
		Bar: sub(bar, "ui/dist"), Screens: sub(screens, "frontend/build"),
		LocalProblem: "Workspace Lokal belum tersedia di versi ini.",
		Device:       name, System: runtime.GOOS, Version: version, Log: log,
	})
	if err != nil {
		return err
	}
	defer running.Close()
	desktop.open(running, slices.Contains(os.Args[1:], hiddenFlag))
	log.Info("Jentera started", "version", version, "system", runtime.GOOS)
	return app.Run()
}

func sub(files fs.FS, dir string) fs.FS {
	inside, err := fs.Sub(files, dir)
	if err != nil {
		panic(err) // The path is a constant.
	}
	return inside
}

// dataDir is where this app keeps everything but its secrets. It stays on this computer,
// so not in a folder that Windows copies between computers.
func dataDir() (string, error) {
	if dir := os.Getenv("JENTERA_DATA"); dir != "" {
		return dir, nil
	}
	switch runtime.GOOS {
	case "windows":
		dir, err := os.UserCacheDir()
		return filepath.Join(dir, "Jentera"), err
	case "darwin":
		dir, err := os.UserConfigDir()
		return filepath.Join(dir, "Jentera"), err
	}
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "jentera"), nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "jentera"), err
}

// openLog keeps the log of this run and, once it is large, the one before.
func openLog(path string) (*os.File, error) {
	if info, err := os.Stat(path); err == nil && info.Size() > 5<<20 {
		if err := os.Rename(path, path+".lama"); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

// open creates the window and the tray.
func (d *desktop) open(running *shell.Shell, hidden bool) {
	d.shell = running
	d.window = d.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "utama", Title: "Jentera", URL: running.Address(), Hidden: hidden,
		Width: 1280, Height: 800, MinWidth: 760, MinHeight: 520,
		Frameless:        runtime.GOOS != "darwin",
		BackgroundColour: application.NewRGB(10, 20, 24),
		Mac:              application.MacWindow{TitleBar: application.MacTitleBarHiddenInset},
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionClipboardRead: application.PermissionAllow,
			application.PermissionMicrophone:    application.PermissionDeny,
			application.PermissionCamera:        application.PermissionDeny,
			application.PermissionGeolocation:   application.PermissionDeny,
		},
	})
	// Closing only hides the window: sessions, notifications, and the tray go on.
	d.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !d.quitting.Load() {
			e.Cancel()
			d.window.Hide()
		}
	})
	size := func(*application.WindowEvent) { running.SetMaximised(d.window.IsMaximised()) }
	for _, kind := range []events.WindowEventType{events.Common.WindowMaximise, events.Common.WindowUnMaximise, events.Common.WindowRestore} {
		d.window.OnWindowEvent(kind, size)
	}
	d.openTray()
}
