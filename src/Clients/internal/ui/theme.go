package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type monitorTheme struct{ fyne.Theme }

var (
	bg     = rgb(0x191919)
	header = rgb(0x093259)
	muted  = rgb(0xc3c3c3)
	light  = rgb(0xdddddd)
	red    = rgb(0xbc2433)
	green  = rgb(0x198754)
	blue   = rgb(0x0d6efd)
)

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: byte(hex >> 16), G: byte(hex >> 8), B: byte(hex), A: 255}
}

func (t monitorTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		return bg
	case theme.ColorNameForeground:
		return light
	case theme.ColorNamePrimary:
		return rgb(0x1b6ec2)
	case theme.ColorNameButton:
		return rgb(0x34516e)
	}
	return t.Theme.Color(n, v)
}

type fieldTheme struct{ fyne.Theme }

func (t fieldTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameButton:
		return rgb(0x7d97b1)
	case theme.ColorNameInputBackground:
		return rgb(0xd0d0d0)
	case theme.ColorNameSuccess:
		return green
	case theme.ColorNameForegroundOnSuccess:
		return color.White
	}
	return t.Theme.Color(n, v)
}

func gradient() fyne.CanvasObject {
	// The bottom 30% of the web gradient is solid.
	return container.NewStack(canvas.NewRectangle(rgb(0x160a19)),
		container.New(fraction{1, .7}, canvas.NewVerticalGradient(rgb(0x052767), rgb(0x160a19))))
}

type fraction struct{ width, height float32 }

func (f fraction) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }
func (f fraction) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Resize(fyne.NewSize(size.Width*f.width, size.Height*f.height))
}

func pad(y, x float32, obj fyne.CanvasObject) *fyne.Container {
	return container.New(layout.NewCustomPaddedLayout(y, y, x, x), obj)
}

func label(value string, size float32, c color.Color, bold bool) *canvas.Text {
	t := canvas.NewText(value, c)
	t.TextSize = size
	t.TextStyle.Bold = bold
	t.Alignment = fyne.TextAlignCenter
	return t
}

func button(title string, icon fyne.Resource, tap func()) *widget.Button {
	b := widget.NewButtonWithIcon(title, icon, tap)
	b.Importance = widget.LowImportance
	return b
}

func card(name string, icon fyne.Resource, content fyne.CanvasObject) fyne.CanvasObject {
	return container.NewStack(gradient(), container.NewVBox(cardHeader(name, icon), content))
}

func cardHeader(name string, icon fyne.Resource) fyne.CanvasObject {
	title := container.NewHBox(widget.NewIcon(icon), label(name, 19, light, name == "JK BMS"))
	return container.NewStack(canvas.NewRectangle(header), pad(3, 5, title))
}

func symbol(name, path string) fyne.Resource {
	return fyne.NewStaticResource(name+".svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><path fill="none" stroke="#ddd" stroke-width="2" d="`+path+`"/></svg>`))
}

var (
	battery = symbol("battery", "M2 6h17v12H2z M22 10v4")
	bulb    = symbol("bulb", "M9 17c0-4-4-4-4-9a7 7 0 0 1 14 0c0 5-4 5-4 9z M9 20h6 M11 23h2")
	sun     = symbol("sun", "M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0 M12 1v3 M12 20v3 M1 12h3 M20 12h3 M4 4l2 2 M18 18l2 2 M4 20l2-2 M18 6l2-2")
	power   = symbol("power", "M12 1v11 M7 5a9 9 0 1 0 10 0")
)
