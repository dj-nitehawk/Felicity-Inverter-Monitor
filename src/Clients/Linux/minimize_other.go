//go:build ci || (wayland && !x11)

package main

import "fyne.io/fyne/v2"

// The headless driver and native Wayland have no minimize event.
func onMinimize(fyne.Window, func() bool) {}
