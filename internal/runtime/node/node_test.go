package node

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
)

func TestNodeInstalledAndUse(t *testing.T) {
	dir := t.TempDir()
	paths := filesystem.NewPaths(dir)
	v20 := filepath.Join(paths.Bin(), "node", "20.11.0")
	v22 := filepath.Join(paths.Bin(), "node", "22.2.0")
	for _, p := range []string{v20, v22} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "node.exe"), []byte(""), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	rt := NewRuntime(paths, logger.New(logger.LevelDebug, nil))
	vers, err := rt.InstalledVersions()
	if err != nil {
		t.Fatal(err)
	}
	found20, found22 := false, false
	for _, v := range vers {
		if v.Version == "20.11.0" {
			found20 = true
		}
		if v.Version == "22.2.0" {
			found22 = true
		}
	}
	if !found20 || !found22 {
		t.Fatalf("expected 20.11.0 and 22.2.0 in %+v", vers)
	}
	if err := rt.Use("22.2.0"); err != nil {
		t.Fatalf("Use(22.2.0) failed: %v", err)
	}
	active, err := rt.ActiveVersion()
	if err != nil {
		t.Fatal(err)
	}
	if active == nil || active.Version != "22.2.0" {
		t.Fatalf("ActiveVersion() = %+v, want 22.2.0", active)
	}
}
