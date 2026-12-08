//go:build windows

package gui

import (
	"fmt"
	"os/exec"
)

func openInSystem(path string) error {
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start(); err != nil {
		return fmt.Errorf("failed to open %s: %w", path, err)
	}
	return nil
}
