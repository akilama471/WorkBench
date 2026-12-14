//go:build !windows

package gui

import "fmt"

// Auto-start is implemented as a Windows service. The settings page stays
// hidden/disabled on other platforms, so these are defensive stubs.

func EnableAutoStart(_ string, _ []string) error {
	return fmt.Errorf("auto-start is only supported on Windows")
}

func DisableAutoStart() error {
	return fmt.Errorf("auto-start is only supported on Windows")
}

func IsAutoStartEnabled() bool {
	return false
}

func autoStartSupported() bool {
	return false
}
