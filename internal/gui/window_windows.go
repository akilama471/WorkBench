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
//
// The Win32 calls below send messages synchronously to the window thread,
// which is blocked until the Gio event loop returns from handling this
// event. Running them on a separate goroutine avoids that deadlock.
func lockWindowFrame(ev app.ViewEvent) {
	v, ok := ev.(app.Win32ViewEvent)
	if !ok || v.HWND == 0 {
		return
	}
	go applyFixedFrame(v.HWND)
}

func applyFixedFrame(hwnd uintptr) {
	style, _, _ := procGetWindowLongPtr.Call(hwnd, gwlStyle)
	if style == 0 {
		return
	}
	if style&(wsThickFrame|wsMaximizeBox) == 0 {
		return
	}
	style &^= wsThickFrame | wsMaximizeBox
	procSetWindowLongPtr.Call(hwnd, gwlStyle, style)
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoZOrder|swpFrameChanged)
}
