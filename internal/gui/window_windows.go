//go:build windows

package gui

import (
	"gioui.org/app"
	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procGetWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos     = user32.NewProc("SetWindowPos")
)

const (
	gwlStyle        = ^uintptr(15) // GWL_STYLE (-16)
	wsThickFrame    = 0x00040000
	wsMaximizeBox   = 0x00010000
	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpFrameChanged = 0x0020
)

// lockWindowFrame removes the resizable border and maximize button while
// keeping minimize and close.
func lockWindowFrame(ev app.ViewEvent) {
	v, ok := ev.(app.Win32ViewEvent)
	if !ok || v.HWND == 0 {
		return
	}
	style, _, _ := procGetWindowLongPtr.Call(v.HWND, gwlStyle)
	if style == 0 {
		return
	}
	style &^= wsThickFrame | wsMaximizeBox
	procSetWindowLongPtr.Call(v.HWND, gwlStyle, style)
	procSetWindowPos.Call(v.HWND, 0, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoZOrder|swpFrameChanged)
}
