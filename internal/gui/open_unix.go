//go:build !windows

package gui

import (
	"fmt"
	"os/exec"
	"runtime"
)

func openInSystem(path string) error {
	cmdName := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmdName = "open"
	}
	if err := exec.Command(cmdName, path).Start(); err != nil {
		return fmt.Errorf("failed to open %s: %w", path, err)
	}
	return nil
}
