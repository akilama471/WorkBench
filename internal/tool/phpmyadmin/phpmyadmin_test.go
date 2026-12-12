package phpmyadmin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akilama471/WorkBench/internal/filesystem"
)

func TestConfigureGeneratesConfigIncPHP(t *testing.T) {
	dir := t.TempDir()
	paths := filesystem.NewPaths(dir)
	pmaDir := filepath.Join(paths.PhpMyAdminDir(), "5.2.1")
	if err := os.MkdirAll(pmaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pmaDir, "index.php"), []byte("<?php"), 0o644); err != nil {
		t.Fatal(err)
	}

	tool := NewTool(paths, nil)
	if !tool.IsInstalled() {
		t.Fatal("expected IsInstalled() true")
	}
	if err := tool.Configure(3307, "apache", false); err != nil {
		t.Fatalf("Configure() failed: %v", err)
	}

	cfg, err := os.ReadFile(filepath.Join(pmaDir, "config.inc.php"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), "'3307'") || !strings.Contains(string(cfg), "blowfish_secret") {
		t.Errorf("unexpected config.inc.php:\n%s", string(cfg))
	}

	alias, err := os.ReadFile(filepath.Join(paths.ApacheConfig(), "conf.d", "phpmyadmin-alias.conf"))
	if err != nil {
		t.Fatalf("expected apache alias config: %v", err)
	}
	content := string(alias)
	if !strings.Contains(content, "Alias \"/phpmyadmin\"") {
		t.Errorf("alias missing Alias directive:\n%s", content)
	}
	if !strings.Contains(content, filepath.ToSlash(pmaDir)) {
		t.Errorf("alias missing install dir:\n%s", content)
	}
}
