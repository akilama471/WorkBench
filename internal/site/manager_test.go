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
	if !strings.Contains(string(data), "SSLCertificateFile") ||
		!strings.Contains(string(data), "proxy:fcgi://127.0.0.1:9000/") ||
		!strings.Contains(string(data), "ProxyFCGISetEnvIf") {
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

func TestSiteManagerPortResolverRenameSwitchAndRollback(t *testing.T) {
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

	projID, err := db.SaveProjectReturningID("Demo", filepath.Join(dir, "www", "demo"), "php")
	if err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(paths, db, ssl.NewManager(paths))
	mgr.SetPortResolver(func(webServer, phpVersion string) Ports {
		if webServer == "nginx" {
			return Ports{HTTP: 8081, HTTPS: 8444, FCGI: 9002}
		}
		return Ports{HTTP: 8080, HTTPS: 8443, FCGI: 9001}
	})

	s := &Site{
		ProjectID:       projID,
		Domain:          "demo.test",
		DocumentRoot:    filepath.Join(dir, "www", "demo"),
		WebServer:       "apache",
		PHPVersion:      "8.2.20",
		ExtraDirectives: "Header set X-Test 1",
	}
	rb, err := mgr.PrepareVhost(s)
	if err != nil {
		t.Fatalf("PrepareVhost failed: %v", err)
	}
	if err := mgr.SaveRecord(s); err != nil {
		t.Fatal(err)
	}
	_ = rb

	apachePath := mgr.VhostPath("apache", "demo.test")
	data, err := os.ReadFile(apachePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "<VirtualHost *:8080>") ||
		!strings.Contains(string(data), "127.0.0.1:9001/") ||
		!strings.Contains(string(data), "Header set X-Test 1") {
		t.Errorf("unexpected apache vhost:\n%s", string(data))
	}

	// Switch to nginx + new domain, then rollback
	s2 := &Site{
		ProjectID:       projID,
		Domain:          "demo2.test",
		DocumentRoot:    filepath.Join(dir, "www", "demo"),
		WebServer:       "nginx",
		PHPVersion:      "8.3.30",
		ExtraDirectives: "add_header X-Test 1;",
	}
	rb2, err := mgr.PrepareVhost(s2)
	if err != nil {
		t.Fatalf("PrepareVhost switch failed: %v", err)
	}
	if _, err := os.Stat(apachePath); !os.IsNotExist(err) {
		t.Error("expected old apache vhost to be removed on switch")
	}
	nginxPath := mgr.VhostPath("nginx", "demo2.test")
	if _, err := os.Stat(nginxPath); err != nil {
		t.Errorf("expected nginx vhost at %s: %v", nginxPath, err)
	}

	if err := rb2(); err != nil {
		t.Fatalf("rollback failed: %v", err)
	}
	if _, err := os.Stat(nginxPath); !os.IsNotExist(err) {
		t.Error("expected nginx vhost to be removed on rollback")
	}
	if _, err := os.Stat(apachePath); err != nil {
		t.Errorf("expected apache vhost to be restored on rollback: %v", err)
	}

	// Reject invalid extra directives
	if err := ValidateExtraDirectives("apache", "<VirtualHost *:80>"); err == nil {
		t.Error("expected apache <VirtualHost> injection to be rejected")
	}
	if err := ValidateExtraDirectives("nginx", "location / {"); err == nil {
		t.Error("expected unbalanced nginx braces to be rejected")
	}
}
