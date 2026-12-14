package pkg

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
)

func sha256Hex(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func serveZip(t *testing.T) (*httptest.Server, []byte) {
	t.Helper()

	zipPath := filepath.Join(t.TempDir(), "php-8.3.30-Win32-vs16-x64.zip")
	createTestZip(t, zipPath, map[string]string{
		"php.exe":             "dummy php binary",
		"php.ini-development": "; php ini dev",
	})

	data, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatalf("failed to read test zip: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv, data
}

func testCatalogManager(t *testing.T) (*Manager, *filesystem.Paths) {
	t.Helper()
	paths := filesystem.NewPaths(t.TempDir())
	mgr := NewManager(paths, logger.New(logger.LevelError, os.Stdout))
	return mgr, paths
}

func testCatalogManifest(url string, data []byte) *Manifest {
	return &Manifest{
		ID:           "php",
		Name:         "PHP",
		Version:      "8.3.30",
		Platform:     runtime.GOOS,
		Architecture: runtime.GOARCH,
		Type:         "runtime",
		Archive:      "zip",
		Download: ManifestDownload{
			URL:    url,
			SHA256: sha256Hex(data),
		},
	}
}

func TestInstallCatalogPackage(t *testing.T) {
	mgr, paths := testCatalogManager(t)
	srv, data := serveZip(t)

	m := testCatalogManifest(srv.URL+"/php.zip", data)
	// A catalog entry must never be able to choose its own install folder.
	m.Install.Directory = filepath.Join("..", "apache", "9.9.9")
	mgr.Repository().Register(m)

	version, err := mgr.InstallCatalog("php", "8.3.30")
	if err != nil {
		t.Fatalf("InstallCatalog() failed: %v", err)
	}
	if version != "8.3.30" {
		t.Errorf("InstallCatalog() version = %q, want 8.3.30", version)
	}

	target := paths.PHPBin("8.3.30")
	if _, err := os.Stat(filepath.Join(target, "php.exe")); err != nil {
		t.Errorf("php.exe not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "php.ini")); err != nil {
		t.Errorf("post-install php.ini was not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.ApacheBin("9.9.9"), "bin", "httpd.exe")); err == nil {
		t.Error("manifest install directory escaped into the Apache tree")
	}
	if !mgr.IsInstalled("php", "8.3.30") {
		t.Error("IsInstalled() should report the package as installed")
	}
}

func TestInstallCatalogRejectsChecksumMismatch(t *testing.T) {
	mgr, paths := testCatalogManager(t)
	srv, data := serveZip(t)

	m := testCatalogManifest(srv.URL+"/php.zip", data)
	m.Download.SHA256 = strings.Repeat("0", 64)
	mgr.Repository().Register(m)

	if _, err := mgr.InstallCatalog("php", "8.3.30"); err == nil {
		t.Fatal("InstallCatalog() should fail on a checksum mismatch")
	}

	if _, err := os.Stat(paths.PHPBin("8.3.30")); !os.IsNotExist(err) {
		t.Errorf("checksum mismatch must not create an install target, stat err = %v", err)
	}

	entries, err := os.ReadDir(paths.CacheDownloads())
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("failed to read download cache: %v", err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".part") || entry.Name() == m.Download.SHA256+".zip" {
			t.Errorf("rejected download left a cache file: %s", entry.Name())
		}
	}
}

func TestInstallCatalogRequiresChecksum(t *testing.T) {
	mgr, paths := testCatalogManager(t)

	var requests int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		http.Error(w, "should not be reached", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	m := testCatalogManifest(srv.URL+"/php.zip", []byte("unused"))
	m.Download.SHA256 = ""
	mgr.Repository().Register(m)

	if _, err := mgr.InstallCatalog("php", "8.3.30"); err == nil {
		t.Fatal("InstallCatalog() should reject a manifest without a checksum")
	}
	if atomic.LoadInt32(&requests) != 0 {
		t.Error("manifest without checksum must be rejected before any network request")
	}
	if _, err := os.Stat(paths.PHPBin("8.3.30")); !os.IsNotExist(err) {
		t.Error("rejected manifest must not create an install target")
	}
}

func TestInstallCatalogSecondInstallDoesNotClobber(t *testing.T) {
	mgr, paths := testCatalogManager(t)
	srv, data := serveZip(t)

	m := testCatalogManifest(srv.URL+"/php.zip", data)
	mgr.Repository().Register(m)

	if _, err := mgr.InstallCatalog("php", "8.3.30"); err != nil {
		t.Fatalf("first InstallCatalog() failed: %v", err)
	}

	if _, err := mgr.InstallCatalog("php", "8.3.30"); err == nil {
		t.Fatal("second InstallCatalog() should fail")
	}

	got, err := os.ReadFile(filepath.Join(paths.PHPBin("8.3.30"), "php.exe"))
	if err != nil {
		t.Fatalf("existing install was damaged: %v", err)
	}
	if string(got) != "dummy php binary" {
		t.Errorf("existing install was overwritten: %q", got)
	}
}

func TestInstallCatalogUnknownVersion(t *testing.T) {
	mgr, _ := testCatalogManager(t)

	_, err := mgr.InstallCatalog("php", "0.0.1")
	if err == nil {
		t.Fatal("InstallCatalog() should fail for an unknown version")
	}
	if !strings.Contains(err.Error(), "not available") && !strings.Contains(err.Error(), "not in the package catalog") {
		t.Errorf("unexpected error: %v", err)
	}
}
