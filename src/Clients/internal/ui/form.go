package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/dj-nitehawk/Felicity-Inverter-Monitor/src/Clients/internal/api"
)

type settingsForm struct {
	*monitor
	ctx    context.Context
	server *api.Client
	saving bool
}

func (f *settingsForm) save(write func() error) {
	if f.saving || f.ctx.Err() != nil {
		return
	}
	f.saving = true
	f.notify("Saving…")
	go func() {
		err := write()
		dispatch(f.ctx, func() {
			f.saving = false
			if err != nil {
				f.notify(err.Error())
				return
			}
			f.load()
			f.notify("Saved. Refreshing settings…")
		})
	}()
}

// Split the row evenly unless the priority buttons need extra space.
type rowLayout struct{}

func (rowLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	left, right := objects[0].MinSize(), objects[1].MinSize()
	return fyne.NewSize(left.Width+right.Width, max(left.Height, right.Height))
}

func (rowLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	width := max(size.Width/2, objects[1].MinSize().Width)
	x := size.Width - width
	h := objects[0].MinSize().Height
	objects[0].Move(fyne.NewPos(0, (size.Height-h)/2))
	objects[0].Resize(fyne.NewSize(x, h))
	objects[1].Move(fyne.NewPos(x, 0))
	objects[1].Resize(fyne.NewSize(width, size.Height))
}

func row(name string, controls fyne.CanvasObject) fyne.CanvasObject {
	fields := container.NewThemeOverride(controls, fieldTheme{theme.LightTheme()})
	right := container.NewStack(canvas.NewRectangle(rgb(0x6c757d)), pad(7, 8, fields))
	return container.NewStack(gradient(), container.New(rowLayout{}, wrappedTitle(name), right))
}

func field(value any) *widget.Entry {
	e := widget.NewEntry()
	e.SetText(fmt.Sprint(value))
	return e
}

func (f *settingsForm) setting(title, name string, value any) fyne.CanvasObject {
	entry := field(value)
	save := widget.NewButton("Save", func() {
		text := entry.Text
		f.save(func() error { return f.server.SaveSetting(f.ctx, name, text) })
	})
	return row(title, container.NewBorder(nil, nil, nil, save, entry))
}

type priority struct {
	label string
	value int
}

func (f *settingsForm) choices(title, name string, current int, options ...priority) fyne.CanvasObject {
	buttons := container.NewVBox()
	for _, option := range options {
		b := widget.NewButton(option.label, func() {
			f.save(func() error { return f.server.SaveSetting(f.ctx, name, strconv.Itoa(option.value)) })
		})
		if option.value == current {
			b.Importance = widget.SuccessImportance
			b.SetIcon(theme.ConfirmIcon())
		}
		buttons.Add(b)
	}
	return row(title, buttons)
}

func wrappedTitle(text string) *widget.Label {
	title := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.Wrapping = fyne.TextWrapWord
	return title
}

func (f *settingsForm) tabs(s api.CurrentSettings) fyne.CanvasObject {
	inverter := container.NewVBox(
		f.setting("Max Combined Charge Current (A)", "CombinedChargeCurrent", s.MaxCombinedChargeCurrent),
		f.setting("Max Grid Charge Current (A)", "UtilityChargeCurrent", s.MaxACChargeCurrent),
		f.choices("Output Source Priority", "OutputPriority", s.OutputPriority,
			priority{"Solar First", 1}, priority{"Solar > Battery > Utility", 2}, priority{"Utility First", 0}),
		f.choices("Battery Charging Priority", "ChargePriority", s.ChargePriority,
			priority{"Solar Only", 3}, priority{"Solar First", 1}, priority{"Solar & Utility", 2}, priority{"Utility First", 0}))
	voltages := container.NewVBox(
		f.setting("Bulk Charge Voltage (V)", "BulkVoltage", s.BulkChargeVoltage),
		f.setting("Float Charge Voltage (V)", "FloatVoltage", s.FloatChargeVoltage),
		f.setting("Discharge Cutoff Voltage (V)", "DischargeCutOff", s.DischargeCuttOffVoltage),
		f.setting("Back To Grid Voltage (V)", "BackToGrid", s.BackToGridVoltage),
		f.setting("Back To Battery Voltage (V)", "BackToBattery", s.BackToBatteryVoltage))
	tabs := container.NewAppTabs(
		container.NewTabItem("Inverter", container.NewVScroll(inverter)),
		container.NewTabItem("Voltages", container.NewVScroll(voltages)),
		container.NewTabItem("System", container.NewVScroll(f.system(*s.SystemSpec))))
	tabs.SelectIndex(f.tab)
	tabs.OnSelected = func(*container.TabItem) { f.tab = tabs.SelectedIndex() }
	return tabs
}

func (f *settingsForm) system(s api.SystemSpec) fyne.CanvasObject {
	pv, ah, volts := field(s.PVMaxCapacity), field(s.BatteryCapacity), field(s.BatteryNominalVoltage)
	start, end := field(s.SunlightStartHour), field(s.SunlightEndHour)
	update := widget.NewButton("Update", func() {
		for _, input := range []struct {
			entry  *widget.Entry
			target *int32
			name   string
		}{
			{pv, &s.PVMaxCapacity, "PV capacity"}, {ah, &s.BatteryCapacity, "Battery capacity"},
			{start, &s.SunlightStartHour, "Daylight start"}, {end, &s.SunlightEndHour, "Daylight end"},
		} {
			n, err := strconv.ParseInt(strings.TrimSpace(input.entry.Text), 10, 32)
			if err != nil {
				f.notify(input.name + " must be a whole number")
				return
			}
			*input.target = int32(n)
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(volts.Text), 64)
		if err != nil {
			f.notify("Enter a valid battery voltage")
			return
		}
		s.BatteryNominalVoltage = v
		spec := s
		f.save(func() error { return f.server.SaveSystem(f.ctx, spec) })
	})
	update.Importance = widget.HighImportance
	return container.NewVBox(
		row("Max PV Generation Capacity (W)", pv), row("Battery Capacity (Ah)", ah),
		row("Battery Voltage (V)", volts), row("Daylight Start (24hr format)", start),
		row("Daylight End (24hr format)", end), update)
}
