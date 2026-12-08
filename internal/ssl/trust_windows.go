//go:build windows

package ssl

import (
	"fmt"
	"os/exec"
	"strings"
)

// TrustCA installs the local Root CA into the Windows Trusted Root Certification Authorities store.
// Requires Administrator privileges.
func (m *Manager) TrustCA() error {
	if _, _, err := m.EnsureCA(); err != nil {
		return err
	}
	cmd := exec.Command("certutil", "-addstore", "-f", "Root", m.CACertPath())
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("certutil -addstore failed (admin rights required): %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// UntrustCA removes the WorkBench Root CA from the Windows Trusted Root store.
// Requires Administrator privileges.
func (m *Manager) UntrustCA() error {
	cmd := exec.Command("certutil", "-delstore", "Root", "WorkBench Local Development CA")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("certutil -delstore failed (admin rights required): %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
