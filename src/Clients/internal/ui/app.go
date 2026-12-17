package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/theme"

	clients "github.com/dj-nitehawk/Felicity-Inverter-Monitor/src/Clients"
)

func New() (fyne.App, *monitorWindow) {
	a := app.NewWithID("com.djnitehawk.invertermon")
	a.Settings().SetTheme(monitorTheme{theme.DarkTheme()})
	a.SetIcon(fyne.NewStaticResource("icon.png", clients.Icon))
	return a, newWindow(a)
}

type monitorWindow struct {
	fyne.Window
	monitor *monitor
}

func newWindow(a fyne.App) *monitorWindow {
	w := a.NewWindow("InverterMon")
	w.SetPadded(false)
	m := newMonitor(a.Preferences(), w)
	// Desktop focus changes leave the stream running until the tray hides the window.
	if a.Driver().Device().IsMobile() {
		a.Lifecycle().SetOnExitedForeground(m.pauseStream)
		a.Lifecycle().SetOnEnteredForeground(m.resume)
	}
	w.SetOnClosed(m.pause)
	// On Android, fyne.Do runs inline until the event loop starts.
	a.Lifecycle().SetOnStarted(func() { m.navigate(live) })
	return &monitorWindow{w, m}
}

func (w *monitorWindow) Hide() {
	w.monitor.pauseStream()
	w.Window.Hide()
}

func (w *monitorWindow) Show() {
	w.Window.Show()
	w.monitor.resume()
}

func (m *monitor) pauseStream() {
	if m.page == live || m.page == bms {
		m.pause()
	}
}
