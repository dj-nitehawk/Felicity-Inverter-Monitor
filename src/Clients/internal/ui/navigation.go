package ui

import (
	"context"
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/dj-nitehawk/Felicity-Inverter-Monitor/src/Clients/internal/api"
)

const (
	live = iota
	bms
	pv
	settings
)

var titles = []string{"Live Stats", "JK BMS", "PV Generation", "Settings"}

type monitor struct {
	window fyne.Window
	prefs  fyne.Preferences
	client *api.Client
	page   int
	date   time.Time
	tab    int
	cancel context.CancelFunc
	paused bool

	side, top     *fyne.Container
	content, body *fyne.Container
	message       *widget.Label
	banner        *container.Scroll
	reconnect     *fyne.Animation
	compact       bool
	draw          func() fyne.CanvasObject
}

func newMonitor(prefs fyne.Preferences, w fyne.Window) *monitor {
	c, err := api.New(prefs.StringWithFallback("server", api.DefaultURL))
	if err != nil {
		c, _ = api.New(api.DefaultURL)
	}
	m := &monitor{window: w, prefs: prefs, client: c, side: container.NewStack(), top: container.NewStack(), body: container.NewStack(), message: widget.NewLabel("")}
	m.message.Wrapping = fyne.TextWrapWord
	m.message.Alignment = fyne.TextAlignCenter
	// Keep recovery controls reachable even for long server errors.
	m.banner = container.NewVScroll(m.message)
	m.banner.SetMinSize(fyne.NewSize(0, 56))
	m.banner.Hide()
	m.content = container.NewBorder(m.banner, nil, nil, nil, m.body)
	w.SetContent(container.New(m, m.side, m.top, pad(8, 8, m.content)))
	return m
}

func (m *monitor) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(320, 300) }

func (m *monitor) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	var x, y float32
	if size.Width >= 641 {
		x = 250
		m.top.Hide()
		m.side.Show()
		m.side.Resize(fyne.NewSize(x, size.Height))
	} else {
		y = 46
		m.side.Hide()
		m.top.Show()
		m.top.Resize(fyne.NewSize(size.Width, y))
	}
	width := size.Width - x
	if small := width < 576; small != m.compact {
		m.compact = small
		if m.draw != nil {
			m.render()
		}
	}
	objects[2].Move(fyne.NewPos(x, y))
	objects[2].Resize(fyne.NewSize(width, size.Height-y))
}

func replace(box *fyne.Container, content fyne.CanvasObject) {
	box.Objects = []fyne.CanvasObject{content}
	box.Refresh()
}

func (m *monitor) navigation() {
	icons := []fyne.Resource{theme.VisibilityIcon(), battery, theme.DocumentIcon(), theme.SettingsIcon()}
	links := container.NewVBox()
	shortcuts := container.NewHBox()
	menu := fyne.NewMenu("")
	for i, title := range titles {
		open := func() { m.navigate(i) }
		b := button(title, icons[i], open)
		b.Alignment = widget.ButtonAlignLeading
		highlight := canvas.NewRectangle(color.Transparent)
		highlight.CornerRadius = 4
		if m.page == i {
			highlight.FillColor = color.NRGBA{255, 255, 255, 64}
		}
		links.Add(container.NewStack(highlight, pad(6, 4, b)))
		menu.Items = append(menu.Items, fyne.NewMenuItem(title, open))
		if i != live {
			short := button("", icons[i], open)
			if i == m.page {
				short.Importance = widget.HighImportance
			}
			shortcuts.Add(short)
		}
	}
	heading := func() *widget.Button { return button("InverterMon", nil, func() { m.navigate(live) }) }
	brand := container.NewStack(canvas.NewRectangle(rgb(0x03173e)), pad(4, 12, container.NewHBox(heading())))
	replace(m.side, container.NewStack(gradient(), container.NewVBox(brand, pad(12, 16, links))))
	toggle := button("", theme.MenuIcon(), func() {
		widget.ShowPopUpMenuAtPosition(menu, m.window.Canvas(), fyne.NewPos(m.top.Size().Width-175, 46))
	})
	row := container.NewHBox(heading(), layout.NewSpacer(), shortcuts, toggle)
	replace(m.top, container.NewStack(gradient(), pad(2, 5, row)))
}

func (m *monitor) showReconnecting() {
	if m.reconnect != nil {
		return
	}
	if m.draw == nil {
		replace(m.body, container.NewCenter(widget.NewButton("Retry now", m.load)))
	}
	frames := [...]string{"Reconnecting.", "Reconnecting..", "Reconnecting..."}
	m.notify(frames[0])
	m.reconnect = fyne.NewAnimation(1200*time.Millisecond, func(progress float32) {
		text := frames[min(int(progress*3), 2)]
		if m.message.Text != text {
			m.message.SetText(text)
		}
	})
	m.reconnect.Curve = fyne.AnimationLinear
	m.reconnect.RepeatCount = fyne.AnimationRepeatForever
	m.reconnect.Start()
}

func (m *monitor) notify(text string) {
	if m.reconnect != nil {
		m.reconnect.Stop()
		m.reconnect = nil
	}
	if m.message.Text == text {
		return
	}
	m.message.SetText(text)
	if text == "" {
		m.banner.Hide()
	} else {
		m.banner.Show()
		m.banner.ScrollToTop()
	}
	m.content.Refresh()
}

func (m *monitor) navigate(page int) {
	if page == pv {
		m.date = time.Now()
	}
	m.page = page
	m.navigation()
	m.load()
}

func (m *monitor) pause() {
	m.paused = true
	m.notify("Paused")
	if m.cancel != nil {
		m.cancel()
	}
}

func (m *monitor) resume() {
	if m.paused {
		m.paused = false
		m.load()
	}
}

func (m *monitor) load() {
	if m.cancel != nil {
		m.cancel()
	}
	if m.paused {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.draw = nil
	m.notify("")
	client := m.client
	replace(m.body, container.NewCenter(widget.NewLabel("Connecting…")))
	switch m.page {
	case live:
		go client.WatchStatus(ctx, readings(ctx, m, m.dashboard))
	case bms:
		go client.WatchBMS(ctx, readings(ctx, m, m.batteryStatus))
	case pv:
		m.generation(ctx)
	case settings:
		m.settingsPage(ctx)
	}
}

// Guard queued updates as well as cancelling requests. A response can be
// waiting for the UI thread when the user changes page or server.
func dispatch(ctx context.Context, fn func()) {
	fyne.Do(func() {
		if ctx.Err() == nil {
			fn()
		}
	})
}

func readings[T any](ctx context.Context, m *monitor, view func(T) fyne.CanvasObject) func(T, error) {
	return func(value T, err error) {
		dispatch(ctx, func() {
			if err != nil {
				m.showReconnecting()
				return
			}
			m.notify("")
			m.draw = func() fyne.CanvasObject { return view(value) }
			m.render()
		})
	}
}

func (m *monitor) render() {
	content := m.draw()
	if m.page == bms {
		content = container.NewVBox(content)
	}
	if len(m.body.Objects) > 0 {
		if scroll, ok := m.body.Objects[0].(*container.Scroll); ok {
			scroll.Content = content
			// Refresh the attached parent so Fyne repaints even when the scrollbars are hidden.
			m.body.Refresh()
			return
		}
	}
	replace(m.body, container.NewVScroll(content))
}

func (m *monitor) serverDialog() {
	entry := widget.NewEntry()
	entry.SetText(m.client.BaseURL)
	entry.Validator = func(s string) error { _, err := api.New(s); return err }
	d := dialog.NewForm("Server URL", "Connect", "Cancel", []*widget.FormItem{widget.NewFormItem("", entry)}, func(ok bool) {
		if !ok {
			return
		}
		c, err := api.New(entry.Text)
		if err != nil {
			dialog.ShowError(err, m.window)
			return
		}
		m.client = c
		m.prefs.SetString("server", c.BaseURL)
		m.load()
	}, m.window)
	d.Resize(fyne.NewSize(min(560, m.window.Canvas().Size().Width-24), 170))
	d.Show()
}
