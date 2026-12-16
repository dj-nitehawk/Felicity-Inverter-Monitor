package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/dj-nitehawk/Felicity-Inverter-Monitor/src/Clients/internal/api"
)

// Preserve the selected local date even when a clock change skips midnight.
func shiftDay(date time.Time, days int) time.Time {
	y, month, day := date.Date()
	return time.Date(y, month, day+days, 0, 0, 0, 0, time.UTC)
}

func (m *monitor) generation(ctx context.Context) {
	date, c := m.date, m.client
	move := func(days int) func() {
		return func() {
			m.date = shiftDay(date, days)
			m.load()
		}
	}
	title := widget.NewLabelWithStyle(date.Format("Monday January 02"), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	title.Wrapping = fyne.TextWrapWord
	title.SizeName = theme.SizeNameHeadingText
	controls := container.NewBorder(nil, nil,
		widget.NewButtonWithIcon("", theme.NavigateBackIcon(), move(-1)),
		widget.NewButtonWithIcon("", theme.NavigateNextIcon(), move(1)), title)
	body := container.NewStack(container.NewCenter(widget.NewLabel("Loading generation…")))
	replace(m.body, container.NewBorder(controls, nil, nil, nil, body))
	go func() {
		day, err := c.Day(ctx, date)
		dispatch(ctx, func() {
			if err != nil {
				m.notify(err.Error())
				replace(body, container.NewCenter(widget.NewButton("Retry", m.load)))
				return
			}
			title.SetText(day.DayName)
			total := label("Total Generation: "+number(day.TotalKiloWattHours)+" kWh", 19, light, true)
			footer := container.NewStack(gradient(), pad(14, 0, total))
			replace(body, container.NewBorder(nil, footer, nil, nil, newChart(day)))
		})
	}()
}

// GraphRange is a minute interval. The server can omit five-minute buckets
// during outages, so space readings by their timestamps when available.
func samples(day api.PVDay) ([]int, []string) {
	peaks := day.WattPeaks
	values := make([]int, len(peaks))
	times := make([]string, len(peaks))
	for i, p := range peaks {
		values[i], times[i] = p.Watts, p.Time
	}
	n := day.GraphTickCount
	if n < 1 || n > 1440 || len(day.GraphRange) != 2 {
		return values, times
	}
	span := day.GraphRange[1] - day.GraphRange[0]
	if span <= 0 || span > 1440 || span%n != 0 {
		return values, times
	}
	start, err := time.Parse("15:04", times[0])
	if err != nil {
		return values, times
	}
	step := time.Duration(span/n) * time.Minute
	buckets := make([]int, n)
	labels := make([]string, n)
	for i := range labels {
		labels[i] = start.Add(time.Duration(i) * step).Format("15:04")
	}
	for _, p := range peaks {
		t, err := time.Parse("15:04", p.Time)
		i := int(t.Sub(start) / step)
		if err != nil || i < 0 || i >= n || labels[i] != p.Time {
			return values, times
		}
		buckets[i] = p.Watts
	}
	return buckets, labels
}

type chartLayout struct{ times []string }

func newChart(day api.PVDay) fyne.CanvasObject {
	values, times := samples(day)
	peak := 5
	for _, v := range values {
		peak = max(peak, v)
	}
	unit := math.Pow10(int(math.Floor(math.Log10(float64(peak) / 5))))
	step := math.Ceil(float64(peak)/5/unit) * unit
	plot := canvas.NewRaster(func(w, h int) image.Image { return area(values, 5*step, w, h) })
	objects := []fyne.CanvasObject{plot}
	for i := 0; i <= 5; i++ {
		objects = append(objects, label(fmt.Sprintf("%.0f", float64(i)*step), 12, muted, false))
	}
	for range 24 {
		objects = append(objects, label("", 12, muted, false))
	}
	return container.New(chartLayout{times}, objects...)
}

func (l chartLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(200, 130) }
func (l chartLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	w, h := max(1, size.Width-68), max(1, size.Height-50)
	objects[0].Move(fyne.NewPos(46, 16))
	objects[0].Resize(fyne.NewSize(w, h))
	for i, obj := range objects[1:7] {
		obj.Move(fyne.NewPos(0, 8+h*(1-float32(i)/5)))
		obj.Resize(fyne.NewSize(40, 16))
	}
	count := min(len(l.times), len(objects)-7, max(2, int(w/58)))
	for i, obj := range objects[7:] {
		if i >= count {
			obj.Hide()
			continue
		}
		idx := int(math.Round(float64(i*(len(l.times)-1)) / float64(max(1, count-1))))
		t := obj.(*canvas.Text)
		t.Text = l.times[idx]
		t.Show()
		t.Move(fyne.NewPos(24+w*float32(idx)/float32(max(1, len(l.times)-1)), 20+h))
		t.Resize(fyne.NewSize(44, 18))
		t.Refresh()
	}
}

func area(values []int, ceiling float64, w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	prev := -1
	for x := 0; x < w; x++ {
		pos := float64(x*(len(values)-1)) / float64(max(1, w-1))
		i := int(pos)
		a, b := float64(values[i]), float64(values[min(i+1, len(values)-1)])
		watts := a + (b-a)*(pos-float64(i))
		top := max(0, min(h-1, int((1-watts/ceiling)*float64(h-1))))
		for y := 0; y < h; y++ {
			if y >= top {
				f := float64(y) / float64(h)
				img.SetNRGBA(x, y, color.NRGBA{uint8(24 + 231*f), uint8(144 + 111*f), 255, 66})
			} else if y%max(1, (h-1)/5) == 0 {
				img.SetNRGBA(x, y, rgb(0x262626))
			}
		}
		if prev < 0 {
			prev = top
		}
		for y := min(top, prev); y <= max(top, prev); y++ {
			img.SetNRGBA(x, y, rgb(0x5598d7))
		}
		prev = top
	}
	return img
}
