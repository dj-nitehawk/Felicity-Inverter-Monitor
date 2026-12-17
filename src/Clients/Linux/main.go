package main

import (
	"context"
	"os"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/systray"
	"github.com/godbus/dbus/v5"

	"github.com/dj-nitehawk/Felicity-Inverter-Monitor/src/Clients/internal/ui"
)

func main() {
	// Native Wayland doesn't report minimize events. Use XWayland when available.
	if os.Getenv("DISPLAY") != "" && os.Getenv("FYNE_PLATFORM") == "" {
		os.Setenv("FYNE_PLATFORM", "x11")
	}

	a, w := ui.New()
	w.Resize(fyne.NewSize(576, 502))
	w.Show()

	bus, err := dbus.SessionBus()
	if tray, ok := a.(desktop.App); ok && err == nil {
		quit := fyne.NewMenuItem("Quit", a.Quit)
		quit.IsQuit = true
		tray.SetSystemTrayMenu(fyne.NewMenu(w.Title(), quit))

		// Restore through the monitor window so live readings resume.
		systray.SetOnTapped(func() {
			fyne.Do(func() {
				w.Show()
				w.RequestFocus()
			})
		})

		hideToTray := func() bool {
			if !trayAvailable(bus) {
				return false
			}
			w.Hide()
			return true
		}
		w.SetCloseIntercept(func() {
			if !hideToTray() {
				a.Quit()
			}
		})
		onMinimize(w.Window, hideToTray)
	}
	a.Run()
}

func trayAvailable(bus *dbus.Conn) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	watcher := bus.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher")
	var host dbus.Variant
	err := watcher.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0,
		"org.kde.StatusNotifierWatcher", "IsStatusNotifierHostRegistered").Store(&host)
	return err == nil && host.Value() == true
}
