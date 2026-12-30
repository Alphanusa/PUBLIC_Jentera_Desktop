package main

import (
	"context"
	"fmt"
	"log/slog"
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

func (d *desktop) quit() {
	d.quitting.Store(true)
	d.app.Quit()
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
	menu := d.app.NewMenu()
	menu.Add("Buka Jentera").OnClick(func(*application.Context) { d.ShowWindow() })
	menu.AddSeparator()
	menu.Add("Keluar dari aplikasi").OnClick(func(*application.Context) { d.quit() })
	d.tray.SetMenu(menu)
	d.shell.OnChange(func(state shell.State) {
		pending := 0
		for _, w := range state.Workspaces {
			pending += w.Pending
		}
		tip := "Jentera"
		if pending > 0 {
			tip = fmt.Sprintf("Jentera, %d izin menunggu", pending)
		}
		d.tray.SetTooltip(tip)
	})
}
