package pkg

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
)

func createTestZip(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	outFile, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("failed to create test zip: %v", err)
	}
	defer outFile.Close()

	w := zip.NewWriter(outFile)
	for name, content := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatalf("failed to add file %s to zip: %v", name, err)
		}
		if _, err := f.Write([]byte(content)); err != nil {
			t.Fatalf("failed to write file %s to zip: %v", name, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("failed to close zip writer: %v", err)
	}
}

func TestInstallLocalZip(t *testing.T) {
	root := t.TempDir()
	paths := filesystem.NewPaths(root)
	log := logger.New(logger.LevelDebug, os.Stdout)
	mgr := NewManager(paths, log)

	zipDir := t.TempDir()

	// Test PHP ZIP
	phpZip := filepath.Join(zipDir, "php-8.3.30-Win32-vs16-x64.zip")
	createTestZip(t, phpZip, map[string]string{
		"php.exe":             "dummy php binary",
		"php.ini-development": "; php ini dev",
	})

	version, err := mgr.InstallLocalZip("php", phpZip)
	if err != nil {
		t.Fatalf("InstallLocalZip php failed: %v", err)
	}
	if version != "8.3.30" {
		t.Errorf("expected version 8.3.30, got %s", version)
	}

	targetPHPDir := paths.PHPBin("8.3.30")
	if _, err := os.Stat(filepath.Join(targetPHPDir, "php.exe")); err != nil {
		t.Errorf("php.exe should exist in target directory %s", targetPHPDir)
	}
	if _, err := os.Stat(filepath.Join(targetPHPDir, "php.ini")); err != nil {
		t.Errorf("php.ini should be auto-created in target directory %s", targetPHPDir)
	}

	// Test Apache ZIP
	apacheZip := filepath.Join(zipDir, "httpd-2.4.63-win64-VS17.zip")
	createTestZip(t, apacheZip, map[string]string{
		"Apache24/bin/httpd.exe":   "dummy httpd binary",
		"Apache24/conf/httpd.conf": "# dummy httpd conf",
	})

	versionApache, err := mgr.InstallLocalZip("apache", apacheZip)
	if err != nil {
		t.Fatalf("InstallLocalZip apache failed: %v", err)
	}
	if versionApache != "2.4.63" {
		t.Errorf("expected version 2.4.63, got %s", versionApache)
	}

	targetApacheDir := paths.ApacheBin("2.4.63")
	if _, err := os.Stat(filepath.Join(targetApacheDir, "bin", "httpd.exe")); err != nil {
		t.Errorf("httpd.exe should exist in target directory %s", targetApacheDir)
	}

	// Test MariaDB ZIP
	mariadbZip := filepath.Join(zipDir, "mariadb-11.7.2-winx64.zip")
	createTestZip(t, mariadbZip, map[string]string{
		"mariadb-11.7.2-winx64/bin/mariadbd.exe": "dummy mariadbd binary",
	})

	versionMaria, err := mgr.InstallLocalZip("mariadb", mariadbZip)
	if err != nil {
		t.Fatalf("InstallLocalZip mariadb failed: %v", err)
	}
	if versionMaria != "11.7.2" {
		t.Errorf("expected version 11.7.2, got %s", versionMaria)
	}

	targetMariaDir := paths.MariaDBBin("11.7.2")
	if _, err := os.Stat(filepath.Join(targetMariaDir, "bin", "mariadbd.exe")); err != nil {
		t.Errorf("mariadbd.exe should exist in target directory %s", targetMariaDir)
	}

	// Test MySQL ZIP
	mysqlZip := filepath.Join(zipDir, "mysql-8.0.36-winx64.zip")
	createTestZip(t, mysqlZip, map[string]string{
		"mysql-8.0.36-winx64/bin/mysqld.exe": "dummy mysqld binary",
	})

	versionMySQL, err := mgr.InstallLocalZip("mysql", mysqlZip)
	if err != nil {
		t.Fatalf("InstallLocalZip mysql failed: %v", err)
	}
	if versionMySQL != "8.0.36" {
		t.Errorf("expected version 8.0.36, got %s", versionMySQL)
	}

	targetMySQLDir := paths.MySQLBin("8.0.36")
	if _, err := os.Stat(filepath.Join(targetMySQLDir, "bin", "mysqld.exe")); err != nil {
		t.Errorf("mysqld.exe should exist in target directory %s", targetMySQLDir)
	}
}

func TestInstallLocalZipPreservesSharedExtractCache(t *testing.T) {
	root := t.TempDir()
	paths := filesystem.NewPaths(root)
	mgr := NewManager(paths, logger.New(logger.LevelError, os.Stdout))

	// Pre-populate the shared extraction cache with unrelated content that must
	// never be moved into an install target.
	cacheExtract := paths.CacheExtract()
	if err := os.MkdirAll(cacheExtract, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(cacheExtract, "marker.txt")
	if err := os.WriteFile(marker, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}

	zipDir := t.TempDir()
	phpZip := filepath.Join(zipDir, "php-8.3.30-Win32-vs16-x64.zip")
	createTestZip(t, phpZip, map[string]string{"php.exe": "dummy php binary"})

	version, err := mgr.InstallLocalZip("php", phpZip)
	if err != nil {
		t.Fatalf("InstallLocalZip failed: %v", err)
	}

	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("shared extract cache content was moved away: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.PHPBin(version), "marker.txt")); err == nil {
		t.Error("cache content leaked into the installed target")
	}
	if _, err := os.Stat(filepath.Join(paths.PHPBin(version), "php.exe")); err != nil {
		t.Errorf("php.exe should exist in target directory: %v", err)
	}
}

func TestInstallLocalZipSecondAttemptDoesNotClobber(t *testing.T) {
	root := t.TempDir()
	paths := filesystem.NewPaths(root)
	mgr := NewManager(paths, logger.New(logger.LevelError, os.Stdout))

	zipDir := t.TempDir()
	phpZip := filepath.Join(zipDir, "php-8.3.30-Win32-vs16-x64.zip")
	createTestZip(t, phpZip, map[string]string{"php.exe": "dummy php binary"})

	version, err := mgr.InstallLocalZip("php", phpZip)
	if err != nil {
		t.Fatalf("first InstallLocalZip failed: %v", err)
	}

	if _, err := mgr.InstallLocalZip("php", phpZip); err == nil {
		t.Fatal("expected second install of the same version to fail")
	}

	data, err := os.ReadFile(filepath.Join(paths.PHPBin(version), "php.exe"))
	if err != nil {
		t.Fatalf("existing installation was damaged: %v", err)
	}
	if string(data) != "dummy php binary" {
		t.Errorf("existing installation was overwritten: %q", string(data))
	}

	// No staging directories or extraction leftovers should remain.
	entries, err := os.ReadDir(filepath.Dir(paths.PHPBin(version)))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != version {
			t.Errorf("unexpected leftover entry in bin/php: %s", entry.Name())
		}
	}

	cacheEntries, err := os.ReadDir(paths.CacheExtract())
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(cacheEntries) != 0 {
		t.Errorf("temporary extraction directories were not cleaned up: %d entries", len(cacheEntries))
	}
}

func TestInstallArchiveUsesUniqueTempDir(t *testing.T) {
	root := t.TempDir()
	paths := filesystem.NewPaths(root)
	mgr := NewManager(paths, logger.New(logger.LevelError, os.Stdout))

	cacheExtract := paths.CacheExtract()
	if err := os.MkdirAll(cacheExtract, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(cacheExtract, "unrelated.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	zipDir := t.TempDir()
	firstZip := filepath.Join(zipDir, "first.zip")
	createTestZip(t, firstZip, map[string]string{"first.txt": "first"})
	secondZip := filepath.Join(zipDir, "second.zip")
	createTestZip(t, secondZip, map[string]string{"second.txt": "second"})

	targetOne := filepath.Join(paths.Bin(), "php", "8.3.30")
	targetTwo := filepath.Join(paths.Bin(), "php", "8.2.20")

	if err := mgr.installArchive(firstZip, targetOne); err != nil {
		t.Fatalf("first installArchive failed: %v", err)
	}
	if err := mgr.installArchive(secondZip, targetTwo); err != nil {
		t.Fatalf("second installArchive failed (shared cache was likely renamed): %v", err)
	}

	if _, err := os.Stat(filepath.Join(targetOne, "first.txt")); err != nil {
		t.Errorf("first archive not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetTwo, "second.txt")); err != nil {
		t.Errorf("second archive not installed: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("shared extract cache was modified: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetOne, "unrelated.txt")); err == nil {
		t.Error("cache marker leaked into the first installed target")
	}
}

func TestMoveDirAtomicRefusesExistingTarget(t *testing.T) {
	dir := t.TempDir()

	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "new.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(dir, "dest")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "existing.txt"), []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := moveDirAtomic(src, dest); err == nil {
		t.Fatal("moveDirAtomic should refuse to overwrite an existing target")
	}

	data, err := os.ReadFile(filepath.Join(dest, "existing.txt"))
	if err != nil {
		t.Fatalf("existing target data was lost: %v", err)
	}
	if string(data) != "existing" {
		t.Errorf("existing target was overwritten: %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(src, "new.txt")); err != nil {
		t.Error("source should be left untouched when the target already exists")
	}
}

func TestInstallTargetRejectsEscapingPaths(t *testing.T) {
	root := t.TempDir()
	mgr := NewManager(filesystem.NewPaths(root), logger.New(logger.LevelError, os.Stdout))

	invalid := []string{
		"",
		"   ",
		"..",
		"../evil",
		filepath.Join("php", "..", "..", "evil"),
		filepath.Join(root, "evil"),
	}
	for _, installDir := range invalid {
		if _, err := mgr.installTarget(installDir); err == nil {
			t.Errorf("installTarget(%q) should have failed", installDir)
		}
	}

	target, err := mgr.installTarget(filepath.Join("php", "8.3.30"))
	if err != nil {
		t.Fatalf("installTarget(valid) failed: %v", err)
	}
	want := filepath.Join(root, "bin", "php", "8.3.30")
	if target != want {
		t.Errorf("installTarget = %q, want %q", target, want)
	}
}
