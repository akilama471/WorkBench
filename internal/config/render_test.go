package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestApplyAndValidateRollback(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "httpd.conf")
	original := []byte("Listen 80\n")
	if err := os.WriteFile(confPath, original, 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager()
	err := mgr.ApplyAndValidate(confPath, []byte("BrokenDirective\n"), func() error {
		return errors.New("syntax error")
	})
	if err == nil {
		t.Fatal("expected validation error")
	}

	got, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Errorf("config not rolled back: got %q, want %q", string(got), string(original))
	}
}

func TestRenderTemplate(t *testing.T) {
	out, err := RenderTemplate("test", "Listen {{.Port}}\n", struct{ Port int }{Port: 8080})
	if err != nil {
		t.Fatalf("RenderTemplate() error = %v", err)
	}
	if string(out) != "Listen 8080\n" {
		t.Errorf("got %q, want %q", string(out), "Listen 8080\n")
	}
}
