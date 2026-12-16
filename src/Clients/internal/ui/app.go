package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/theme"

	clients "github.com/dj-nitehawk/Felicity-Inverter-Monitor/src/Clients"
)

func New() (fyne.App, fyne.Window) {
	a := app.NewWithID("com.djnitehawk.invertermon")
	a.Settings().SetTheme(monitorTheme{theme.DarkTheme()})
	a.SetIcon(fyne.NewStaticResource("icon.png", clients.Icon))
	w := a.NewWindow("InverterMon")
	w.SetPadded(false)
	m := newMonitor(a.Preferences(), w)
	a.Lifecycle().SetOnExitedForeground(func() {
		if m.page == live || m.page == bms {
			m.pause()
		}
	})
	a.Lifecycle().SetOnEnteredForeground(m.resume)
	w.SetOnClosed(m.pause)
	// On Android, fyne.Do runs inline until the event loop starts.
	a.Lifecycle().SetOnStarted(func() { m.navigate(live) })
	return a, w
}
