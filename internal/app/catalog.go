package app

import (
	"strings"

	"github.com/akilama471/WorkBench/internal/logger"
)

// CatalogPackage is a catalog entry exposed to the CLI and GUI. It deliberately
// excludes download URLs and checksums so frontends never handle trust data.
type CatalogPackage struct {
	ID        string
	Name      string
	Version   string
	Type      string
	Platform  string
	Arch      string
	Size      int64
	Installed bool
}

// CatalogPackages returns the bundled catalog entries for the running platform.
func (a *Application) CatalogPackages() []CatalogPackage {
	if a.PackageManager == nil {
		return nil
	}

	manifests := a.PackageManager.Catalog()
	packages := make([]CatalogPackage, 0, len(manifests))
	for _, m := range manifests {
		packages = append(packages, CatalogPackage{
			ID:        m.ID,
			Name:      m.Name,
			Version:   m.Version,
			Type:      m.Type,
			Platform:  m.Platform,
			Arch:      m.Architecture,
			Size:      m.Size,
			Installed: a.PackageManager.IsInstalled(m.ID, m.Version),
		})
	}
	return packages
}

// CatalogVersions lists catalog versions for a package ID on this platform,
// newest first.
func (a *Application) CatalogVersions(id string) []string {
	if a.PackageManager == nil {
		return nil
	}
	return a.PackageManager.Repository().Versions(strings.ToLower(strings.TrimSpace(id)))
}

// InstallCatalogPackage downloads and installs a catalog package.
func (a *Application) InstallCatalogPackage(serviceType, version string) (string, error) {
	a.log.Info(logger.CategoryPackage, "installing catalog package", "service", serviceType, "version", version)
	installed, err := a.PackageManager.InstallCatalog(serviceType, version)
	if err != nil {
		return "", err
	}
	a.finishPackageInstall(serviceType, installed)
	return installed, nil
}
