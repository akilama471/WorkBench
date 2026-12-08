package config

import (
	"bytes"
	"fmt"
	"os"
	"text/template"
)

// RenderTemplate executes a Go text/template with data and returns the rendered bytes.
func RenderTemplate(name, tmplText string, data any) ([]byte, error) {
	t, err := template.New(name).Parse(tmplText)
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("execute template %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// ApplyAndValidate backs up destPath, writes content, and runs validate.
// If validate returns an error, the previous file contents are restored.
func (m *Manager) ApplyAndValidate(destPath string, content []byte, validate func() error) error {
	prev, readErr := os.ReadFile(destPath)
	existed := readErr == nil
	if readErr != nil && !os.IsNotExist(readErr) {
		return fmt.Errorf("read existing config %s: %w", destPath, readErr)
	}

	if err := m.Backup(destPath); err != nil {
		return fmt.Errorf("backup %s: %w", destPath, err)
	}

	if err := m.Save(destPath, content); err != nil {
		return err
	}

	if validate == nil {
		return nil
	}

	if err := validate(); err != nil {
		if existed {
			_ = os.WriteFile(destPath, prev, 0o644)
		} else {
			_ = os.Remove(destPath)
		}
		return fmt.Errorf("config validation failed (rolled back): %w", err)
	}
	return nil
}
