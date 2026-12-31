//go:build !headless

package main

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/alphanusa/public_jentera_desktop/shell"
)

// desktop does for the shell what needs the operating system.
type desktop struct {
	app      *application.App
	window   *application.WebviewWindow
	tray     *application.SystemTray
	shell    *shell.Shell
	quitting atomic.Bool
	notices  atomic.Uint64

	trayMu    sync.Mutex
	trayTip   string
	trayShown []trayEntry
}

var _ shell.Native = (*desktop)(nil)

func (d *desktop) OpenBrowser(address string) error { return d.app.Browser.OpenURL(address) }

func (d *desktop) ShowWindow() {
	if d.window == nil {
		return
	}
	d.window.Show()
	if d.window.IsMinimised() {
		d.window.UnMinimise()
	}
	d.window.Focus()
}

func (d *desktop) Window(action string) {
	switch action {
	case "minimise":
		d.window.Minimise()
	case "maximise":
		d.window.ToggleMaximise()
	case "close":
		d.window.Close()
	case "quit":
		d.quitting.Store(true)
		d.app.Quit()
	}
}

func (d *desktop) Focused() bool {
	return d.window != nil && d.window.IsVisible() && d.window.IsFocused()
}

func (d *desktop) Autostart() bool {
	on, err := d.app.Autostart.IsEnabled()
	return err == nil && on
}

func (d *desktop) SetAutostart(on bool) error {
	if !on {
		return d.app.Autostart.Disable()
	}
	return d.app.Autostart.EnableWithOptions(application.AutostartOptions{Arguments: []string{hiddenFlag}})
}

func (d *desktop) PickFolder(title, start string) (string, error) {
	return picked(d.app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true).
		SetTitle(title).SetButtonText("Pilih").SetDirectory(start).AttachToWindow(d.window).PromptForSingleSelection())
}

func (d *desktop) PickProgram(title string) (string, error) {
	dialog := d.app.Dialog.OpenFile().CanChooseFiles(true).SetTitle(title).SetButtonText("Pilih").AttachToWindow(d.window)
	if runtime.GOOS == "windows" {
		dialog.AddFilter("Program", "*.exe")
	}
	return picked(dialog.PromptForSingleSelection())
}

// picked tells apart that the user chose nothing. The error of Wails for that on Windows is
// in a package of its own.
func picked(path string, err error) (string, error) {
	if err != nil && strings.Contains(err.Error(), "cancelled by user") {
		return "", nil
	}
	return path, err
}

func (d *desktop) Notify(n shell.Notification) {
	err := notifications.New().SendNotification(notifications.NotificationOptions{
		ID:    fmt.Sprintf("jentera-%d", d.notices.Add(1)),
		Title: n.Title, Body: n.Body,
		Data: map[string]any{"workspace": n.Workspace, "path": n.Path},
	})
	if err != nil {
		slog.Warn("sending a notification failed", "error", err)
	}
}

// notifier starts the notifications, without which the app still works.
type notifier struct{ log *slog.Logger }

// ServiceStartup runs before the first window opens.
func (n *notifier) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	if err := notifications.New().ServiceStartup(ctx, options); err != nil {
		n.log.Warn("this computer shows no notifications", "error", err)
	}
	return nil
}

// ServiceShutdown runs when the app quits.
func (*notifier) ServiceShutdown() error { return notifications.New().ServiceShutdown() }

// openTray shows the icon that stays when the window is closed.
func (d *desktop) openTray() {
	notifications.New().OnNotificationResponse(func(result notifications.NotificationResult) {
		if result.Error != nil {
			slog.Warn("reading a click on a notification failed", "error", result.Error)
			return
		}
		id, _ := result.Response.UserInfo["workspace"].(string)
		path, _ := result.Response.UserInfo["path"].(string)
		d.shell.Open(id, path)
	})
	d.tray = d.app.SystemTray.New()
	d.tray.SetIcon(icon)
	d.tray.SetTooltip("Jentera")
	d.tray.OnClick(d.ShowWindow)
	d.shell.OnChange(d.showTray)
}

// showTray brings the menu and the tooltip up to date.
func (d *desktop) showTray(state shell.State) {
	pending := 0
	for _, w := range state.Workspaces {
		pending += w.Pending
	}
	tip := "Jentera"
	if pending > 0 {
		tip = fmt.Sprintf("Jentera, %d izin menunggu", pending)
	}
	entries := trayMenu(state)
	d.trayMu.Lock()
	defer d.trayMu.Unlock()
	if d.trayTip != tip {
		d.trayTip = tip
		d.tray.SetTooltip(tip)
	}
	if slices.Equal(entries, d.trayShown) {
		return // An open menu closes when it is replaced.
	}
	d.trayShown = entries
	menu := d.app.NewMenu()
	for _, e := range entries {
		run := func(*application.Context) { d.choose(e) }
		switch e.kind {
		case trayLine:
			menu.AddSeparator()
		case trayText:
			menu.Add(e.label).SetEnabled(false)
		case trayAllow, trayForbid:
			menu.AddCheckbox(e.label, e.kind == trayForbid).OnClick(run)
		default:
			menu.Add(e.label).OnClick(run)
		}
	}
	d.tray.SetMenu(menu)
}

func (d *desktop) choose(e trayEntry) {
	switch e.kind {
	case trayOpen:
		d.ShowWindow()
	case trayAllow:
		d.shell.Ask("allow", e.workspace)
	case trayForbid:
		d.shell.Ask("forbid", e.workspace)
	case trayStop:
		d.shell.Ask("stop", "")
	case trayQuit:
		d.shell.Quit()
	}
}

const (
	trayText = iota
	trayLine
	trayAllow
	trayForbid
	trayOpen
	trayStop
	trayQuit
)

type trayEntry struct {
	kind             int
	label, workspace string
}

func trayMenu(state shell.State) []trayEntry {
	var menu []trayEntry
	if c := state.Computer; c != nil {
		// In the order of the tabs, one line for each workspace that has terminals here.
		for _, w := range state.Workspaces {
			n := 0
			for _, t := range c.Sessions {
				if t.Running && t.Workspace == w.ID {
					n++
				}
			}
			if n > 0 {
				menu = append(menu, trayEntry{kind: trayText, label: fmt.Sprintf("%d sesi AI dari %s di komputer ini", n, w.Name)})
			}
		}
		allowed := map[string]bool{}
		for _, l := range c.Links {
			allowed[l.Workspace] = l.Allowed
		}
		for _, w := range state.Workspaces {
			if w.Host == "" {
				continue
			}
			kind := trayAllow
			if allowed[w.ID] {
				kind = trayForbid
			}
			menu = append(menu, trayEntry{kind: kind, label: "Izinkan " + w.Name, workspace: w.ID})
		}
		if len(menu) > 0 {
			menu = append(menu, trayEntry{kind: trayLine})
		}
	}
	menu = append(menu, trayEntry{kind: trayOpen, label: "Buka Jentera"})
	if state.Computer.Running() > 0 {
		menu = append(menu, trayEntry{kind: trayStop, label: "Hentikan semua sesi di komputer ini"})
	}
	return append(menu, trayEntry{kind: trayLine}, trayEntry{kind: trayQuit, label: "Keluar dari aplikasi"})
}
