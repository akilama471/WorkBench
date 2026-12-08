package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akilama471/WorkBench/internal/database"
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/ssl"
)

func TestSiteManagerAddListRemove(t *testing.T) {
	dir := t.TempDir()
	paths := filesystem.NewPaths(dir)
	db, err := database.Open(paths.Database())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Initialize(); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(paths, db, ssl.NewManager(paths))

	err = mgr.Add(&Site{
		Domain:       "myapp",
		DocumentRoot: filepath.Join(dir, "www", "myapp"),
		WebServer:    "apache",
		SSLEnabled:   true,
	})
	if err != nil {
		t.Fatalf("Add() failed: %v", err)
	}

	vhostPath := filepath.Join(paths.ApacheConfig(), "sites-enabled", "myapp.test.conf")
	data, err := os.ReadFile(vhostPath)
	if err != nil {
		t.Fatalf("expected vhost at %s: %v", vhostPath, err)
	}
	if !strings.Contains(string(data), "SSLCertificateFile") || !strings.Contains(string(data), "proxy:fcgi://127.0.0.1:9000/") {
		t.Errorf("unexpected vhost contents:\n%s", string(data))
	}

	list, err := mgr.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Domain != "myapp.test" {
		t.Fatalf("List() = %+v, want myapp.test", list)
	}

	if err := mgr.Remove("myapp.test"); err != nil {
		t.Fatalf("Remove() failed: %v", err)
	}
	if _, err := os.Stat(vhostPath); !os.IsNotExist(err) {
		t.Error("expected vhost file to be deleted on Remove")
	}
}
