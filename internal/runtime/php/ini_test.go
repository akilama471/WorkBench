package php

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureINIEnablesRequiredExtensionsWhenPresent(t *testing.T) {
	dir := t.TempDir()
	extDir := filepath.Join(dir, "ext")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Simulate Windows PHP extension files.
	for _, name := range []string{"php_mysqli.dll", "php_mbstring.dll", "php_openssl.dll"} {
		if err := os.WriteFile(filepath.Join(extDir, name), []byte(""), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// php.ini-development style: extensions commented out.
	dev := ";extension=mysqli\n;extension=mbstring\n;extension=openssl\n"
	if err := os.WriteFile(filepath.Join(dir, "php.ini-development"), []byte(dev), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := EnsureINI(dir, INIOptions{ErrorLog: filepath.Join(dir, "php_errors.log")}); err != nil {
		t.Fatalf("EnsureINI failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "php.ini"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{"extension=mysqli", "extension=mbstring", "extension=openssl"} {
		if !strings.Contains(content, want) {
			t.Fatalf("expected %q enabled in php.ini:\n%s", want, content)
		}
	}
	if strings.Contains(content, ";extension=mysqli") {
		t.Fatalf("mysqli should not remain commented:\n%s", content)
	}
}

func TestEnsureINIDoesNotEnableMissingExtensions(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "ext"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Only mysqli exists.
	if err := os.WriteFile(filepath.Join(dir, "ext", "php_mysqli.dll"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "php.ini"), []byte("[PHP]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := EnsureINI(dir, INIOptions{}); err != nil {
		t.Fatalf("EnsureINI failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "php.ini"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "extension=php_mysqli.dll") && !strings.Contains(content, "extension=mysqli") {
		t.Fatalf("mysqli should be enabled:\n%s", content)
	}
	if strings.Contains(strings.ToLower(content), "extension=php_zip.dll") || strings.Contains(strings.ToLower(content), "\nextension=zip") {
		t.Fatalf("zip should not be enabled when dll missing:\n%s", content)
	}
}
