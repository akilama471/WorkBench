//go:build windows

package platform

import (
	"fmt"
	"os/exec"
)

func openFolder(dirPath string) error {
	if err := exec.Command("explorer.exe", dirPath).Start(); err != nil {
		return fmt.Errorf("failed to open explorer for %s: %w", dirPath, err)
	}
	return nil
}

func openURL(rawURL string) error {
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL).Start(); err != nil {
		return fmt.Errorf("failed to open URL %s: %w", rawURL, err)
	}
	return nil
}

func openPath(target string) error {
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start(); err != nil {
		return fmt.Errorf("failed to open %s: %w", target, err)
	}
	return nil
}
