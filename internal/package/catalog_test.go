package pkg

import (
	"encoding/json"
	"strings"
	"testing"
)

func testManifest() *Manifest {
	return &Manifest{
		ID:           "php",
		Name:         "PHP",
		Version:      "8.3.30",
		Platform:     "windows",
		Architecture: "amd64",
		Type:         "runtime",
		Archive:      "zip",
		Download: ManifestDownload{
			URL:    "https://example.com/php.zip",
			SHA256: strings.Repeat("a", 64),
		},
	}
}

func marshalCatalog(t *testing.T, schema int, packages ...*Manifest) []byte {
	t.Helper()
	data, err := json.Marshal(CatalogFile{Schema: schema, Packages: packages})
	if err != nil {
		t.Fatalf("failed to marshal catalog: %v", err)
	}
	return data
}

func TestBundledCatalogIsValid(t *testing.T) {
	manifests, err := BundledCatalog()
	if err != nil {
		t.Fatalf("BundledCatalog() failed: %v", err)
	}
	if len(manifests) == 0 {
		t.Fatal("bundled catalog is empty")
	}

	for _, m := range manifests {
		if m.Platform != "windows" || m.Architecture != "amd64" {
			t.Errorf("unexpected platform for %s: %s/%s", m.ID, m.Platform, m.Architecture)
		}
		if !strings.HasPrefix(m.Download.URL, "https://") {
			t.Errorf("catalog URL for %s is not https: %s", m.ID, m.Download.URL)
		}
		if len(m.Download.SHA256) != 64 {
			t.Errorf("catalog checksum for %s %s is invalid", m.ID, m.Version)
		}
		if err := m.ValidateForCatalog(); err != nil {
			t.Errorf("catalog entry %s %s is invalid: %v", m.ID, m.Version, err)
		}
	}

	// Every supported service/runtime in the beta catalog should be discoverable
	// through the repository for its target platform.
	repo := NewRepository()
	repo.Replace(manifests)
	for _, id := range []string{"apache", "mariadb", "php", "node", "python", "mailpit", "phpmyadmin"} {
		if len(repo.Versions(id)) == 0 {
			t.Errorf("bundled catalog has no versions for %s", id)
		}
	}
}

func TestParseCatalogRejectsInvalidEntries(t *testing.T) {
	tests := []struct {
		name string
		data func(t *testing.T) []byte
	}{
		{
			name: "wrong schema",
			data: func(t *testing.T) []byte { return marshalCatalog(t, 99, testManifest()) },
		},
		{
			name: "no packages",
			data: func(t *testing.T) []byte { return marshalCatalog(t, CatalogSchemaVersion) },
		},
		{
			name: "duplicate entry",
			data: func(t *testing.T) []byte {
				return marshalCatalog(t, CatalogSchemaVersion, testManifest(), testManifest())
			},
		},
		{
			name: "missing checksum",
			data: func(t *testing.T) []byte {
				m := testManifest()
				m.Download.SHA256 = ""
				return marshalCatalog(t, CatalogSchemaVersion, m)
			},
		},
		{
			name: "short checksum",
			data: func(t *testing.T) []byte {
				m := testManifest()
				m.Download.SHA256 = "abc123"
				return marshalCatalog(t, CatalogSchemaVersion, m)
			},
		},
		{
			name: "insecure url",
			data: func(t *testing.T) []byte {
				m := testManifest()
				m.Download.URL = "http://example.com/php.zip"
				return marshalCatalog(t, CatalogSchemaVersion, m)
			},
		},
		{
			name: "unknown package id",
			data: func(t *testing.T) []byte {
				m := testManifest()
				m.ID = "definitely-not-a-package"
				return marshalCatalog(t, CatalogSchemaVersion, m)
			},
		},
		{
			name: "version with path separator",
			data: func(t *testing.T) []byte {
				m := testManifest()
				m.Version = "../../evil"
				return marshalCatalog(t, CatalogSchemaVersion, m)
			},
		},
		{
			name: "unsupported archive",
			data: func(t *testing.T) []byte {
				m := testManifest()
				m.Archive = "tar.gz"
				return marshalCatalog(t, CatalogSchemaVersion, m)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseCatalog(tt.data(t)); err == nil {
				t.Error("expected invalid catalog to be rejected")
			}
		})
	}
}

func TestNormalizePlatformAndArch(t *testing.T) {
	platforms := map[string]string{
		"Windows": "windows",
		"win64":   "windows",
		"linux":   "linux",
		"macOS":   "darwin",
		"darwin":  "darwin",
	}
	for in, want := range platforms {
		if got := NormalizePlatform(in); got != want {
			t.Errorf("NormalizePlatform(%q) = %q, want %q", in, got, want)
		}
	}

	archs := map[string]string{
		"x64":     "amd64",
		"x86_64":  "amd64",
		"win64":   "amd64",
		"AMD64":   "amd64",
		"x86":     "386",
		"win32":   "386",
		"aarch64": "arm64",
		"arm64":   "arm64",
	}
	for in, want := range archs {
		if got := NormalizeArch(in); got != want {
			t.Errorf("NormalizeArch(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRepositoryOrdersVersionsNewestFirst(t *testing.T) {
	repo := NewRepository()
	for _, version := range []string{"8.3.9", "8.3.10", "8.2.20"} {
		m := testManifest()
		m.Version = version
		repo.Register(m)
	}

	got := repo.Versions("php")
	want := []string{"8.3.10", "8.3.9", "8.2.20"}
	if len(got) != len(want) {
		t.Fatalf("Versions() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Versions() = %v, want %v", got, want)
		}
	}

	// Aliases must resolve to the same canonical entry.
	if _, ok := repo.Find("php", "8.3.10", "Windows", "x64"); !ok {
		t.Error("Find() should normalize platform/architecture aliases")
	}
	if _, ok := repo.Find("php", "8.3.10", "linux", "amd64"); ok {
		t.Error("Find() should not match a different platform")
	}
}

func TestParseCatalogAllowsLoopbackHTTPForTests(t *testing.T) {
	m := testManifest()
	m.Download.URL = "http://127.0.0.1:8080/php.zip"
	if _, err := ParseCatalog(marshalCatalog(t, CatalogSchemaVersion, m)); err != nil {
		t.Fatalf("loopback catalog URL should be accepted: %v", err)
	}
}
