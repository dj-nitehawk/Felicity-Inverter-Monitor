package ui

import (
	"context"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func (m *monitor) settingsPage(ctx context.Context) {
	server := widget.NewButtonWithIcon("Server URL", theme.ComputerIcon(), m.serverDialog)
	client := m.client
	address := widget.NewLabel(client.BaseURL)
	address.Truncation = fyne.TextTruncateEllipsis
	body := container.NewStack(container.NewCenter(widget.NewLabel("Reading settings…")))
	replace(m.body, container.NewBorder(container.NewBorder(nil, nil, nil, server, address), nil, nil, nil, body))
	go func() {
		settings, err := client.Settings(ctx)
		dispatch(ctx, func() {
			if err != nil {
				m.notify(err.Error())
				replace(body, container.NewCenter(widget.NewButton("Retry", m.load)))
				return
			}
			m.notify("")
			form := &settingsForm{monitor: m, ctx: ctx, server: client}
			replace(body, form.tabs(settings))
		})
	}()
}
