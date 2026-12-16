package ui

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/dj-nitehawk/Felicity-Inverter-Monitor/src/Clients/internal/api"
)

func TestFormatting(t *testing.T) {
	s := api.BMSStatus{AvailableCapacity: 86.32, PackCapacity: 332, PackNominalVoltage: 51.2, TimeHrs: 7, TimeMins: 42}
	if capacity(s, true) != "4.4 kWh / 17 kWh" || capacity(s, false) != "86.3 Ah / 332 Ah" {
		t.Fatal(capacity(s, true), capacity(s, false))
	}
	now := time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	if remaining(s, false, now) != "7 Hrs 42 Mins" || remaining(s, true, now) != "4:12 PM" || remaining(s, true, now.Add(12*time.Hour)) != "Thursday 4:12 AM" {
		t.Fatal("end time")
	}
	if mode(1, "NONE", "BULK") != "BULK" || mode(9, "POWER") != "9" {
		t.Fatal("mode")
	}
}

func TestBMSTogglesFitPhone(t *testing.T) {
	a := test.NewTempApp(t)
	a.Settings().SetTheme(monitorTheme{theme.DarkTheme()})
	m := monitor{compact: true, prefs: a.Preferences(), body: container.NewStack()}
	m.body.Resize(fyne.NewSize(344, 683))
	for _, tc := range []struct {
		text string
		size float32
	}{
		{"16.1 kWh / 16.4 kWh", 17},
		{"Wednesday 11:59 PM", 16},
	} {
		toggle := m.toggle("test", false, tc.size, func(bool) string { return tc.text })
		// 360 logical pixels, with page padding, column gap and inset.
		if width := toggle.MinSize().Width; width > 166 {
			t.Errorf("%q needs %.1f pixels", tc.text, width)
		}
	}
}

func TestShiftDayAcrossSkippedMidnight(t *testing.T) {
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	// Midnight did not exist on September 6.
	for _, days := range []int{-1, 1} {
		date := time.Date(2026, 9, 6-days, 0, 30, 0, 0, zone)
		if got := shiftDay(date, days); api.DayNumber(got) != api.DayNumber(date)+days {
			t.Errorf("shift %v by %d days: got %v", date, days, got)
		}
	}
}

func TestSamples(t *testing.T) {
	day := api.PVDay{GraphRange: []int{0, 20}, GraphTickCount: 4, WattPeaks: []api.WattPeak{{Time: "06:00", Watts: 500}, {Time: "06:10", Watts: 700}}}
	v, labels := samples(day)
	if len(v) != 4 || v[2] != 700 || labels[3] != "06:15" {
		t.Fatal(v, labels)
	}
	day.GraphRange = nil
	v, _ = samples(day)
	if len(v) != 2 || v[1] != 700 {
		t.Fatal(v)
	}
}

// The software test driver normally executes fyne.Do immediately on the
// caller. Queue callbacks so that only the test thread touches the widgets.
type queuedApp struct {
	fyne.App
	driver *queuedDriver
}

func (a queuedApp) Driver() fyne.Driver { return a.driver }

type queuedDriver struct {
	fyne.Driver
	queue chan func()
}

func (d *queuedDriver) DoFromGoroutine(fn func(), wait bool) {
	if wait {
		fn()
		return
	}
	d.queue <- fn
}

func hasText(obj fyne.CanvasObject, want string) bool {
	switch v := obj.(type) {
	case *canvas.Text:
		return v.Text == want
	case *widget.Button:
		return v.Text == want
	case *container.Scroll:
		return hasText(v.Content, want)
	case *fyne.Container:
		for _, child := range v.Objects {
			if hasText(child, want) {
				return true
			}
		}
	}
	return false
}

func findTabs(obj fyne.CanvasObject) *container.AppTabs {
	switch v := obj.(type) {
	case *container.AppTabs:
		return v
	case *fyne.Container:
		for _, child := range v.Objects {
			if tabs := findTabs(child); tabs != nil {
				return tabs
			}
		}
	}
	return nil
}

func findButton(obj fyne.CanvasObject, title string) *widget.Button {
	switch v := obj.(type) {
	case *widget.Button:
		if v.Text == title {
			return v
		}
	case *container.Scroll:
		return findButton(v.Content, title)
	case *container.ThemeOverride:
		return findButton(v.Content, title)
	case *fyne.Container:
		for _, child := range v.Objects {
			if b := findButton(child, title); b != nil {
				return b
			}
		}
	}
	return nil
}

func TestStackedDashboard(t *testing.T) {
	test.NewTempApp(t)
	m := monitor{compact: true}
	for _, grid := range []int{0, 500} {
		cards := m.dashboard(api.InverterStatus{GridWatts: grid, LoadWatts: new(int)}).(*fyne.Container)
		for _, height := range []float32{683, 782, 320} {
			cards.Resize(fyne.NewSize(344, max(height, cards.MinSize().Height)))
			var bottom float32
			for _, card := range cards.Objects {
				if card.Position().Y < bottom || card.Size().Height < card.MinSize().Height {
					t.Fatal("overlapping or clipped card", height, grid)
				}
				bottom = card.Position().Y + card.Size().Height
			}
			want := max(height*0.8, cards.MinSize().Height)
			if bottom < want-1 || bottom > want+1 {
				t.Fatalf("dashboard height %.1f, want %.1f (viewport %.1f, grid %d W)", bottom, want, height, grid)
			}
		}
	}
}

func TestLongErrorLeavesRoomForControls(t *testing.T) {
	a := test.NewTempApp(t)
	w := test.NewTempWindow(t, container.NewStack())
	m := newMonitor(a.Preferences(), w)
	w.Content().Resize(fyne.NewSize(360, 320))
	m.notify(strings.Repeat("server error\n", 75))
	m.banner.ScrollToBottom()
	if m.banner.Offset.Y == 0 {
		t.Error("full error details should be available by scrolling")
	}
	if !m.banner.Visible() || m.body.Size().Height < 120 {
		t.Fatalf("error left %.1f pixels for server and retry buttons", m.body.Size().Height)
	}
}

func TestReconnectMessageLayout(t *testing.T) {
	a := test.NewTempApp(t)
	w := test.NewTempWindow(t, container.NewStack())
	m := newMonitor(a.Preferences(), w)
	w.Content().Resize(fyne.NewSize(360, 745))
	m.page = bms
	update := readings(t.Context(), m, m.batteryStatus)
	update(api.BMSStatus{}, context.DeadlineExceeded)
	if m.reconnect == nil || !m.banner.Visible() {
		t.Fatal("missing initial reconnect animation")
	}
	anim := m.reconnect
	for i, want := range []string{"Reconnecting.", "Reconnecting..", "Reconnecting..."} {
		anim.Tick(float32(i) / 2)
		if m.message.Text != want {
			t.Fatalf("frame %d: got %q, want %q", i, m.message.Text, want)
		}
	}
	update(api.BMSStatus{}, context.Canceled)
	if m.reconnect != anim {
		t.Fatal("another failure restarted the animation")
	}

	status := api.BMSStatus{Cells: map[int]float64{1: 3.3}}
	update(status, nil)
	pos, size := m.body.Position(), m.body.Size()
	update(api.BMSStatus{}, context.Canceled)
	if m.reconnect == nil || m.message.Text != "Reconnecting..." || !hasText(m.body, "3.300 V") {
		t.Fatal("missing reconnect message or last reading")
	}
	if m.body.Position().Y <= pos.Y {
		t.Fatal("reconnect message overlaps the readings")
	}
	update(status, nil)
	if m.reconnect != nil || m.banner.Visible() {
		t.Fatal("reconnect animation still visible after recovery")
	}
	if m.body.Position() != pos || m.body.Size() != size {
		t.Fatalf("readings did not reclaim the message space: %v %v", m.body.Position(), m.body.Size())
	}
	update(api.BMSStatus{}, context.Canceled)
	m.pause()
	if m.reconnect != nil {
		t.Fatal("reconnect animation still running while paused")
	}
}

func TestNavigation(t *testing.T) {
	a := test.NewTempApp(t)
	d := &queuedDriver{a.Driver(), make(chan func(), 16)}
	fyne.SetCurrentApp(queuedApp{a, d})
	t.Cleanup(func() { fyne.SetCurrentApp(a) })
	pump := func() {
		t.Helper()
		select {
		case fn := <-d.queue:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("no UI update")
		}
	}
	var streams, reads, writes atomic.Int32
	closed := make(chan struct{}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status", "/api/bms-status":
			streams.Add(1)
			if r.URL.Path == "/api/status" {
				fmt.Fprint(w, `[{"o":1234,"l":3}`)
			} else {
				fmt.Fprint(w, `[{"f":{"16":3.333,"1":3.335},"m":100,"u":51.2}`)
			}
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			closed <- struct{}{}
		case "/api/settings/get-setting-values":
			reads.Add(1)
			fmt.Fprint(w, `{"outputPriority":2,"systemSpec":{"pV_MaxCapacity":4500}}`)
		case "/api/settings/set-setting/OutputPriority/1":
			writes.Add(1)
			fmt.Fprint(w, "true")
		default:
			if r.URL.Path != fmt.Sprintf("/api/pv-log/get-pv-for-day/%d", api.DayNumber(time.Now())) {
				t.Errorf("unexpected %s", r.URL)
			}
			fmt.Fprint(w, `{"dayName":"Wednesday December 16","wattPeaks":[{"Time":"06:00","Watts":10}],"totalKiloWattHours":3.5}`)
		}
	}))
	defer server.Close()
	a.Preferences().SetString("server", server.URL+"/")
	w := newWindow(a)
	defer w.Close()
	m := w.monitor
	m.navigate(live)
	pump()
	if !hasText(m.body, "1234") || !hasText(m.body, "BATTERY") {
		t.Fatal("first unclosed reading not shown")
	}
	for _, width := range []float32{1280, 390, 641, 640} {
		w.Content().Resize(fyne.NewSize(width, 820))
		if m.side.Visible() != (width >= 641) || m.top.Visible() != (width < 641) {
			t.Fatal(width)
		}
	}
	waitClosed := func() {
		select {
		case <-closed:
		case <-time.After(2 * time.Second):
			t.Fatal("stream left open")
		}
	}
	lifecycle := a.Lifecycle().(interface {
		OnExitedForeground() func()
		OnEnteredForeground() func()
	})
	if exit := lifecycle.OnExitedForeground(); exit != nil {
		exit()
	}
	mobile := a.Driver().Device().IsMobile()
	if m.paused != mobile {
		t.Fatalf("after focus loss, paused = %t, want %t", m.paused, mobile)
	}
	if !mobile {
		w.Hide()
	}
	waitClosed()
	if !m.banner.Visible() || m.message.Text != "Paused" {
		t.Error("paused readings still appear live")
	}
	if mobile {
		lifecycle.OnEnteredForeground()()
	} else {
		w.Show()
		w.Show()
	}
	pump()
	if m.banner.Visible() {
		t.Error("pause message still visible after resume")
	}
	m.navigate(bms)
	waitClosed()
	pump()
	if !hasText(m.body, "3.333 V") || !hasText(m.body, "16") {
		t.Fatal("missing cell")
	}
	w.Hide()
	waitClosed()
	w.Show()
	pump()
	m.navigate(pv)
	waitClosed()
	pump()
	if !hasText(m.body, "Total Generation: 3.5 kWh") {
		t.Fatal("missing chart")
	}
	m.navigate(settings)
	pump()
	if streams.Load() != 4 || reads.Load() != 1 || writes.Load() != 0 {
		t.Fatal("unexpected requests on navigation")
	}
	tabs := findTabs(m.body)
	if tabs == nil {
		t.Fatal("settings tabs missing")
	}
	tabs.SelectIndex(1)
	tabs.SelectIndex(2)
	tabs.SelectIndex(0)
	if writes.Load() != 0 {
		t.Fatal("changing tabs wrote to the inverter")
	}
	solar := findButton(tabs.Selected().Content, "Solar First")
	if solar == nil {
		t.Fatal("output priority control missing")
	}
	test.Tap(solar)
	test.Tap(solar)
	pump()
	pump()
	if writes.Load() != 1 || reads.Load() != 2 {
		t.Fatal("expected one save and one refresh")
	}
}
