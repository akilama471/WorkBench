//go:build !windows

package gui

import "gioui.org/app"

// lockWindowFrame is a no-op on non-Windows platforms; the fixed min/max
// window size already prevents resizing there.
func lockWindowFrame(app.ViewEvent) {}
