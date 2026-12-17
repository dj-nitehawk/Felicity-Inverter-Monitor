//go:build !ci && (!wayland || x11)

package main

// #cgo pkg-config: x11
// #include <X11/Xlib.h>
import "C"

import (
	"unsafe"

	"fyne.io/fyne/v2"
	"github.com/go-gl/glfw/v3.4/glfw"
)

func onMinimize(w fyne.Window, hideToTray func() bool) {
	// Fyne exposes the GLFW context after the window has been shown.
	win, ok := w.(interface{ RunWithContext(func()) })
	if !ok || glfw.GetPlatform() != glfw.PlatformX11 {
		return
	}
	win.RunWithContext(func() {
		glfw.GetCurrentContext().SetIconifyCallback(func(view *glfw.Window, minimized bool) {
			if !minimized || !hideToTray() {
				return
			}
			// Hide only unmaps the window. If the window manager already unmapped
			// it on minimize, it needs an explicit withdrawal to clear the taskbar.
			display := (*C.Display)(unsafe.Pointer(glfw.GetX11Display()))
			C.XWithdrawWindow(display, C.Window(view.GetX11Window()), C.XDefaultScreen(display))
		})
	})
}
