package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanProjectsAutoProvisionsDomainAndRespectsOptOut(t *testing.T) {
	root := t.TempDir()
	app, err := New(root)
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	if err := app.Startup(); err != nil {
		t.Fatalf("Startup() failed: %v", err)
	}
	defer app.Close()
	app.hostsFilePath = filepath.Join(root, "hosts")

	projDir := filepath.Join(app.Paths().WWW(), "Blog App")
	if err := os.MkdirAll(filepath.Join(projDir, "public"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := app.ScanProjects(); err != nil {
		t.Fatalf("ScanProjects() failed: %v", err)
	}

	details, err := app.ListProjectDetails()
	if err != nil {
		t.Fatalf("ListProjectDetails() failed: %v", err)
	}
	if len(details) != 1 || details[0].Site == nil {
		t.Fatalf("expected 1 project with auto-provisioned site, got %+v", details)
	}
	s := details[0].Site
	if s.Domain != "blog-app.test" {
		t.Errorf("domain = %q, want blog-app.test", s.Domain)
	}
	if s.DocumentRoot != projDir {
		t.Errorf("docroot = %q, want %q", s.DocumentRoot, projDir)
	}

	// Disable domain and re-scan: opt-out must be respected
	if _, err := app.SaveProjectSettings(projDir, ProjectSiteSettings{Enabled: false}); err != nil {
		t.Fatalf("disable domain failed: %v", err)
	}
	if _, err := app.ScanProjects(); err != nil {
		t.Fatalf("second ScanProjects() failed: %v", err)
	}
	details, err = app.ListProjectDetails()
	if err != nil {
		t.Fatal(err)
	}
	if details[0].Site != nil {
		t.Errorf("expected disabled domain to stay disabled after re-scan, got %+v", details[0].Site)
	}

	// Re-enable with Nginx, custom domain, PHP version, and extra directives
	warnings, err := app.SaveProjectSettings(projDir, ProjectSiteSettings{
		Enabled:         true,
		Domain:          "custom-blog.test",
		DocumentRoot:    projDir,
		WebServer:       "nginx",
		PHPVersion:      "8.2.20",
		ExtraDirectives: "client_max_body_size 32M;",
	})
	if err != nil {
		t.Fatalf("SaveProjectSettings failed: %v", err)
	}
	_ = warnings

	nginxConf := app.SiteManager.VhostPath("nginx", "custom-blog.test")
	data, err := os.ReadFile(nginxConf)
	if err != nil {
		t.Fatalf("expected nginx conf at %s: %v", nginxConf, err)
	}
	if !strings.Contains(string(data), "client_max_body_size 32M;") {
		t.Errorf("expected extra directives in nginx conf:\n%s", string(data))
	}

	// RemoveProject removes site & vhost but keeps project files
	if err := app.RemoveProject(projDir); err != nil {
		t.Fatalf("RemoveProject failed: %v", err)
	}
	if _, err := os.Stat(nginxConf); !os.IsNotExist(err) {
		t.Error("expected nginx conf to be removed on RemoveProject")
	}
	if _, err := os.Stat(projDir); err != nil {
		t.Errorf("project directory should still exist on disk: %v", err)
	}
}
