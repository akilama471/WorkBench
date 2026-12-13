//go:build darwin

package platform

import (
	"fmt"
	"os/exec"
)

func openFolder(dirPath string) error {
	if err := exec.Command("open", dirPath).Start(); err != nil {
		return fmt.Errorf("failed to open folder %s: %w", dirPath, err)
	}
	return nil
}

func openURL(rawURL string) error {
	if err := exec.Command("open", rawURL).Start(); err != nil {
		return fmt.Errorf("failed to open URL %s: %w", rawURL, err)
	}
	return nil
}

func openPath(target string) error {
	return openURL(target)
}
