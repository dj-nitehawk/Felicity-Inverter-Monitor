package main

import (
	"context"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"github.com/godbus/dbus/v5"

	"github.com/dj-nitehawk/Felicity-Inverter-Monitor/src/Clients/internal/ui"
)

func main() {
	a, w := ui.New()
	w.Resize(fyne.NewSize(576, 502))
	if tray, ok := a.(desktop.App); ok {
		setupTray(a, tray, w)
	}
	w.ShowAndRun()
}

func setupTray(a fyne.App, tray desktop.App, w fyne.Window) {
	bus, err := dbus.SessionBus()
	if err != nil {
		return
	}

	show := fyne.NewMenuItem("Show InverterMon", func() {
		w.Show()
		w.RequestFocus()
	})
	quit := fyne.NewMenuItem("Quit", a.Quit)
	quit.IsQuit = true
	tray.SetSystemTrayMenu(fyne.NewMenu(w.Title(), show, fyne.NewMenuItemSeparator(), quit))
	tray.SetSystemTrayWindow(w)

	// A desktop without a tray host would leave a hidden window inaccessible.
	watcher := bus.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher")
	w.SetCloseIntercept(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		var host dbus.Variant
		err := watcher.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0,
			"org.kde.StatusNotifierWatcher", "IsStatusNotifierHostRegistered").Store(&host)
		if err != nil || host.Value() != true {
			a.Quit()
			return
		}
		w.Hide()
	})
}
