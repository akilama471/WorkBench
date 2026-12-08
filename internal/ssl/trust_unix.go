//go:build !windows

package ssl

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// TrustCA installs the local Root CA into the OS trust store (requires root/sudo).
func (m *Manager) TrustCA() error {
	if _, _, err := m.EnsureCA(); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("security", "add-trusted-cert", "-d", "-r", "trustRoot", "-k", "/Library/Keychains/System.keychain", m.CACertPath())
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("security add-trusted-cert failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	default:
		dest := "/usr/local/share/ca-certificates/workbench-ca.crt"
		data, err := os.ReadFile(m.CACertPath())
		if err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return fmt.Errorf("write %s (root required): %w", dest, err)
		}
		out, err := exec.Command("update-ca-certificates").CombinedOutput()
		if err != nil {
			return fmt.Errorf("update-ca-certificates failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
}

// UntrustCA removes the WorkBench Root CA from the OS trust store.
func (m *Manager) UntrustCA() error {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("security", "delete-certificate", "-c", "WorkBench Local Development CA").CombinedOutput()
		if err != nil {
			return fmt.Errorf("security delete-certificate failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	default:
		_ = os.Remove("/usr/local/share/ca-certificates/workbench-ca.crt")
		out, err := exec.Command("update-ca-certificates", "--fresh").CombinedOutput()
		if err != nil {
			return fmt.Errorf("update-ca-certificates failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
}
