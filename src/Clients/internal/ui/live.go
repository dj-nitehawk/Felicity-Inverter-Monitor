package ui

import (
	"fmt"
	"image/color"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/dj-nitehawk/Felicity-Inverter-Monitor/src/Clients/internal/api"
)

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func mode(value int, names ...string) string {
	if value < 0 || value >= len(names) {
		return strconv.Itoa(value)
	}
	return names[value]
}

func bar(percent int) fyne.CanvasObject {
	track := canvas.NewRectangle(rgb(0x002952))
	track.SetMinSize(fyne.NewSize(1, 3))
	fill := container.New(fraction{float32(max(0, min(percent, 100))) / 100, 1}, canvas.NewRectangle(blue))
	return container.NewStack(track, fill)
}

func readingCard(name string, icon fyne.Resource, percent int, body fyne.CanvasObject) fyne.CanvasObject {
	top := container.New(layout.NewCustomPaddedVBoxLayout(0), cardHeader(name, icon), bar(percent))
	return container.NewStack(gradient(), container.NewBorder(top, nil, nil, nil, body))
}

// Share spare height in proportion to each card's readings. On short screens
// the scroll container keeps the full minimum height instead of clipping.
type dashboardColumn struct{}

const cardGap = 8

func (dashboardColumn) MinSize(cards []fyne.CanvasObject) fyne.Size {
	return layout.NewCustomPaddedVBoxLayout(cardGap).MinSize(cards)
}

func (column dashboardColumn) Layout(cards []fyne.CanvasObject, size fyne.Size) {
	gaps := float32(len(cards)-1) * cardGap
	minimum := column.MinSize(cards).Height - gaps
	if minimum <= 0 {
		return
	}
	scale := max(1, (size.Height*0.8-gaps)/minimum)
	var y float32
	for _, card := range cards {
		height := card.MinSize().Height * scale
		card.Move(fyne.NewPos(0, y))
		card.Resize(fyne.NewSize(size.Width, height))
		y += height + cardGap
	}
}

func metric(v any, unit string, size float32, c color.Color) fyne.CanvasObject {
	return container.NewVBox(label(fmt.Sprint(v), size, c, true), label(unit, 14, light, true))
}

func (m *monitor) dashboard(s api.InverterStatus) fyne.CanvasObject {
	var large, medium, small float32 = 39, 20, 16
	content := container.NewVBox()
	if m.compact {
		large, medium, small = 32, 20, 14
		content = container.New(dashboardColumn{})
	}
	if s.GridWatts > 100 {
		content.Add(card("Grid Usage", power, metric(s.GridWatts, "W", large, red)))
	}
	output := readingCard("Output Load", bulb, s.LoadPercentage, container.NewVBox(
		layout.NewSpacer(), metric(*s.LoadWatts, "W", large, red), layout.NewSpacer(),
		container.NewGridWithColumns(3, metric(s.OutputVoltage, "V", medium, muted),
			container.NewCenter(label(mode(s.WorkingMode, "POWER", "STANDBY", "BYPASS", "BATTERY", "FAULT", "LINE", "CHARGING"), small, muted, true)),
			metric(s.LoadCurrent, "A", medium, muted)), layout.NewSpacer()))
	solar := readingCard("Solar Power", sun, s.PVPotential, container.NewVBox(
		layout.NewSpacer(), metric(s.PVWatts, "W", large, green), layout.NewSpacer(),
		container.NewGridWithColumns(2, metric(s.PVVoltage, "V", medium, muted), metric(s.PVCurrent, "A", medium, muted)), layout.NewSpacer()))
	if m.compact {
		content.Add(output)
		content.Add(solar)
	} else {
		content.Add(container.NewGridWithColumns(2, output, solar))
	}
	rate := s.ChargeRate
	if rate <= 0 {
		rate = max(0, s.DischargeRate)
	}
	flow := func(title string, watts, amps int, c color.Color) fyne.CanvasObject {
		return container.NewVBox(label(title, small, muted, true),
			layout.NewSpacer(), metric(watts, "W", large, c),
			layout.NewSpacer(), metric(amps, "A", medium, muted))
	}
	voltage := container.NewStack(gradient(), container.NewVBox(
		label(mode(s.ChargeMode, "VOLTAGE", "BULK", "ABSORB", "FLOAT"), small, muted, true),
		layout.NewSpacer(),
		label(number(s.BatteryVoltage), large, muted, true),
		layout.NewSpacer(),
		label("V", medium, muted, true),
		layout.NewSpacer(),
		container.NewStack(canvas.NewRectangle(rgb(0x03182c)), label(number(rate)+" C", medium, muted, true))))
	content.Add(readingCard("Battery", battery, s.DischargePotential,
		pad(4, 0, container.NewGridWithColumns(3,
			flow("Charging", s.ChargeWatts, s.ChargeCurrent, red), voltage,
			flow("Discharging", s.DischargeWatts, s.DischargeCurrent, green)))))
	return content
}

func capacity(s api.BMSStatus, kwh bool) string {
	available, total, unit := s.AvailableCapacity, float64(s.PackCapacity), "Ah"
	if kwh {
		available *= s.PackNominalVoltage / 1000
		total *= s.PackNominalVoltage / 1000
		unit = "kWh"
	}
	one := func(v float64) string { return number(math.RoundToEven(v*10)/10) + " " + unit }
	return one(available) + " / " + one(total)
}

func remaining(s api.BMSStatus, end bool, now time.Time) string {
	if !end {
		return fmt.Sprintf("%d Hrs %d Mins", s.TimeHrs, s.TimeMins)
	}
	// Match BMSStatus.GetTimeString's fixed UTC+05:30 clock.
	now = now.In(time.FixedZone("IST", 19800))
	then := now.Add(time.Duration(s.TimeHrs*60+s.TimeMins) * time.Minute)
	if api.DayNumber(then) != api.DayNumber(now) {
		return then.Format("Monday 3:04 PM")
	}
	return then.Format("3:04 PM")
}

// Keep the BMS readings tappable without the usual bold button styling.
type toggleTheme struct {
	fyne.Theme
	textSize float32
}

func (t toggleTheme) Font(style fyne.TextStyle) fyne.Resource {
	style.Bold = false
	return t.Theme.Font(style)
}

func (t toggleTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return t.textSize
	case theme.SizeNameInnerPadding:
		return 1
	}
	return t.Theme.Size(name)
}

func (m *monitor) toggle(key string, initial bool, size float32, format func(bool) string) fyne.CanvasObject {
	on := m.prefs.BoolWithFallback(key, initial)
	text := format(on)
	// Fyne measures button text as bold even with the regular font override.
	// Allow for the column gap, outer inset and button padding.
	available := m.body.Size().Width/2 - 8
	if width := fyne.MeasureText(text, size, fyne.TextStyle{Bold: true}).Width; available > 0 && width > available {
		size = float32(math.Floor(float64(size * available / width)))
	}
	b := button(text, nil, func() {
		m.prefs.SetBool(key, !on)
		m.render()
	})
	return container.NewThemeOverride(b, toggleTheme{theme.Current(), size})
}

func (m *monitor) batteryStatus(s api.BMSStatus) fyne.CanvasObject {
	var large float32 = 39
	if m.compact {
		large = 28
	}
	divider := canvas.NewRectangle(rgb(0x3c3c3c))
	divider.SetMinSize(fyne.NewSize(1, 1))
	percent := container.New(layout.NewCustomPaddedVBoxLayout(0),
		container.New(layout.NewCustomPaddedLayout(4, 0, 48, 48), divider),
		label(fmt.Sprintf("%d%%", s.CapacityPct), large, light, false))
	available := container.NewStack(canvas.NewRectangle(color.NRGBA{80, 94, 139, 66}),
		m.toggle("kWh", true, 17, func(on bool) string { return capacity(s, on) }))
	pack := container.NewBorder(
		label(fmt.Sprintf("%.1f V", s.PackVoltage), large, blue, true),
		available, nil, nil, percent)
	var timeLeft fyne.CanvasObject
	current := container.New(layout.NewCustomPaddedVBoxLayout(1))
	if s.AvgCurrentAmps == 0 {
		current.Add(label("Holding Voltage", 17, muted, true))
	} else {
		name, c := "Discharging", red
		if s.IsCharging {
			name, c = "Charging", green
		}
		current.Add(label(name, 20, c, true))
		current.Add(label(fmt.Sprintf("%.2f C / %d W", s.CRate, s.AvgPowerWatts), 16, rgb(0x6c757d), true))
		timeLeft = m.toggle("endTime", false, 16, func(on bool) string { return remaining(s, on, time.Now()) })
	}
	if s.IsWarning {
		warning := widget.NewLabelWithStyle("Protection!", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
		warning.Importance = widget.DangerImportance
		current.Add(warning)
	}
	flow := container.NewBorder(
		label(fmt.Sprintf("%.1f A", s.AvgCurrentAmps), large, light, true),
		timeLeft, nil, nil, container.NewCenter(current))

	stat := func(title, value string) fyne.CanvasObject {
		return container.NewVBox(label(title, 13, light, false), label(value, 13, light, true))
	}
	temperatures := container.NewGridWithColumns(3, stat("Mosfet", number(s.MosTemp)+" °C"),
		stat("Probe 1", number(s.Temp1)+" °C"), stat("Probe 2", number(s.Temp2)+" °C"))
	volts := func(v float64) string { return fmt.Sprintf("%.3f V", v) }
	stats := container.NewGridWithColumns(2,
		container.NewStack(gradient(), container.NewVBox(
			stat(fmt.Sprintf("Min Cell: %d", s.MinCell.Key), volts(s.MinCell.Value)),
			stat(fmt.Sprintf("Max Cell: %d", s.MaxCell.Key), volts(s.MaxCell.Value)))),
		container.NewStack(gradient(), container.NewVBox(
			stat("Cell Delta", volts(s.CellDiff)), stat("Cell Average", volts(s.AvgCellVoltage)))))
	cells := container.NewGridWithColumns(4)
	for _, n := range slices.Sorted(maps.Keys(s.Cells)) {
		badge := canvas.NewRectangle(color.Transparent)
		badge.CornerRadius = 5
		badge.StrokeColor = muted
		badge.StrokeWidth = 1
		id := container.NewStack(badge, pad(4, 3, label(fmt.Sprintf("%02d", n), 12, light, true)))
		cells.Add(container.NewCenter(container.NewHBox(id, label(volts(s.Cells[n]), 12, light, false))))
	}
	if len(s.Cells) == 0 {
		return card("JK BMS", battery, widget.NewLabel("No cell readings"))
	}
	summary := container.NewGridWithColumns(2,
		container.New(layout.NewCustomPaddedLayout(8, 0, 4, 0), pack),
		container.NewStack(gradient(), container.New(layout.NewCustomPaddedLayout(8, 0, 0, 4), flow)))
	details := pad(4, 4, container.NewVBox(
		container.NewStack(canvas.NewRectangle(color.NRGBA{A: 0x3b}), pad(4, 0, temperatures)),
		stats, cells))
	return container.NewStack(gradient(), container.New(layout.NewCustomPaddedVBoxLayout(0),
		cardHeader("JK BMS", battery), summary, details))
}
