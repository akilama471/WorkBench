package pkg

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed catalog/default.json
var defaultCatalogJSON []byte

const (
	// CatalogSchemaVersion is the schema understood by this build.
	CatalogSchemaVersion = 1
	// maxCatalogEntries protects against accidental or hostile oversized
	// catalogs.
	maxCatalogEntries = 5000
)

// CatalogFile is the on-disk/embedded catalog document.
type CatalogFile struct {
	Schema   int         `json:"schema"`
	Updated  string      `json:"updated,omitempty"`
	Packages []*Manifest `json:"packages"`
}

var (
	bundledOnce sync.Once
	bundled     []*Manifest
	bundledErr  error
)

// BundledCatalog returns the catalog compiled into the binary. It is parsed
// once and must be treated as read-only by callers.
func BundledCatalog() ([]*Manifest, error) {
	bundledOnce.Do(func() {
		bundled, bundledErr = ParseCatalog(defaultCatalogJSON)
	})
	return bundled, bundledErr
}

// ParseCatalog decodes and validates a catalog document. Every entry is
// normalized and checked for duplicate (id, version, platform, arch) keys.
func ParseCatalog(data []byte) ([]*Manifest, error) {
	var file CatalogFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse catalog: %w", err)
	}
	if file.Schema != CatalogSchemaVersion {
		return nil, fmt.Errorf("unsupported catalog schema %d: expected %d", file.Schema, CatalogSchemaVersion)
	}
	if len(file.Packages) == 0 {
		return nil, fmt.Errorf("catalog contains no packages")
	}
	if len(file.Packages) > maxCatalogEntries {
		return nil, fmt.Errorf("catalog contains too many packages: %d", len(file.Packages))
	}

	seen := make(map[string]bool, len(file.Packages))
	for i, manifest := range file.Packages {
		if manifest == nil {
			return nil, fmt.Errorf("catalog entry %d is empty", i)
		}
		manifest.Normalize()
		if err := manifest.ValidateForCatalog(); err != nil {
			return nil, fmt.Errorf("catalog entry %d (%s %s): %w", i, manifest.ID, manifest.Version, err)
		}
		key := repoKey(manifest.ID, manifest.Version, manifest.Platform, manifest.Architecture)
		if seen[key] {
			return nil, fmt.Errorf("duplicate catalog entry for %s %s (%s/%s)", manifest.ID, manifest.Version, manifest.Platform, manifest.Architecture)
		}
		seen[key] = true
	}
	return file.Packages, nil
}
