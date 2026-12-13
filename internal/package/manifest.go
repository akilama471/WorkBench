package pkg

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
)

// Manifest describes a single downloadable package build. It is used both for
// the bundled catalog (see catalog/default.json) and for explicit manifest
// files.
type Manifest struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Version      string           `json:"version"`
	Platform     string           `json:"platform"`
	Architecture string           `json:"architecture"`
	Type         string           `json:"type"`
	Archive      string           `json:"archive"`
	Size         int64            `json:"size,omitempty"`
	Download     ManifestDownload `json:"download"`
	Install      ManifestInstall  `json:"install"`
}

type ManifestDownload struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

type ManifestInstall struct {
	Directory string `json:"directory"`
}

var (
	supportedPackageIDs = map[string]bool{
		"apache":     true,
		"nginx":      true,
		"mariadb":    true,
		"mysql":      true,
		"mailpit":    true,
		"php":        true,
		"node":       true,
		"python":     true,
		"phpmyadmin": true,
	}
	supportedPackageTypes = map[string]bool{
		"service": true,
		"runtime": true,
		"tool":    true,
	}
	packageIDRegex     = regexp.MustCompile(`^[a-z0-9]+$`)
	packageVersionExpr = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,3}([-+][0-9A-Za-z][0-9A-Za-z.-]*)?$`)
	sha256HexRegex     = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read manifest %s: %w", path, err)
	}

	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("failed to parse manifest %s: %w", path, err)
	}

	manifest.Normalize()
	if err := manifest.Validate(); err != nil {
		return nil, fmt.Errorf("manifest validation failed: %w", err)
	}

	return &manifest, nil
}

// Normalize rewrites platform, architecture, package ID, archive type and
// checksum into their canonical form. It is safe to call more than once.
func (m *Manifest) Normalize() {
	m.ID = strings.ToLower(strings.TrimSpace(m.ID))
	m.Platform = NormalizePlatform(m.Platform)
	m.Architecture = NormalizeArch(m.Architecture)
	m.Archive = NormalizeArchive(m.Archive)
	m.Download.SHA256 = strings.ToLower(strings.TrimSpace(m.Download.SHA256))
	m.Download.URL = strings.TrimSpace(m.Download.URL)
	m.Version = strings.TrimSpace(m.Version)
	m.Type = strings.ToLower(strings.TrimSpace(m.Type))
}

// NormalizePlatform maps common platform aliases onto the canonical GOOS-like
// values used by the catalog.
func NormalizePlatform(platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "windows", "win", "win32", "win64", "windows_amd64":
		return "windows"
	case "linux", "linux64":
		return "linux"
	case "darwin", "mac", "macos", "osx", "macosx":
		return "darwin"
	default:
		return strings.ToLower(strings.TrimSpace(platform))
	}
}

// NormalizeArch maps architecture aliases (x64, win64, x86_64, ...) onto the
// canonical GOARCH-like values used by the catalog.
func NormalizeArch(arch string) string {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "amd64", "x64", "x86_64", "x86-64", "win64", "64", "64bit", "64-bit":
		return "amd64"
	case "386", "x86", "i386", "i486", "i586", "i686", "win32", "32", "32bit", "32-bit":
		return "386"
	case "arm64", "aarch64", "winarm64":
		return "arm64"
	case "arm", "armv7", "armv7l", "armhf":
		return "arm"
	default:
		return strings.ToLower(strings.TrimSpace(arch))
	}
}

// NormalizeArchive returns the canonical archive type. An empty value defaults
// to zip because ZIP is the only archive format the installer understands.
func NormalizeArchive(archive string) string {
	archive = strings.ToLower(strings.TrimSpace(archive))
	if archive == "" {
		return "zip"
	}
	return archive
}

func (m *Manifest) Validate() error {
	if m.ID == "" {
		return fmt.Errorf("manifest ID is required")
	}
	if !packageIDRegex.MatchString(m.ID) {
		return fmt.Errorf("manifest ID %q is invalid", m.ID)
	}
	if m.Version == "" {
		return fmt.Errorf("manifest version is required")
	}
	if strings.ContainsAny(m.Version, `/\`) {
		return fmt.Errorf("manifest version %q must not contain path separators", m.Version)
	}
	if m.Download.URL == "" {
		return fmt.Errorf("download URL is required")
	}
	if m.Platform == "" {
		return fmt.Errorf("platform is required")
	}
	if m.Architecture == "" {
		return fmt.Errorf("architecture is required")
	}
	if m.Download.SHA256 != "" && !sha256HexRegex.MatchString(m.Download.SHA256) {
		return fmt.Errorf("download sha256 must be 64 hexadecimal characters")
	}
	if NormalizeArchive(m.Archive) != "zip" {
		return fmt.Errorf("unsupported archive type %q: only zip is supported", m.Archive)
	}
	if _, err := parseDownloadURL(m.Download.URL); err != nil {
		return err
	}
	return nil
}

// ValidateForCatalog is the stricter validation applied to entries that will be
// downloaded automatically from a catalog. Catalog installs must be predictable
// and verifiable: known package ID, valid version, HTTPS (loopback allowed for
// tests) and a mandatory checksum.
func (m *Manifest) ValidateForCatalog() error {
	m.Normalize()
	if err := m.Validate(); err != nil {
		return err
	}
	if !supportedPackageIDs[m.ID] {
		return fmt.Errorf("unsupported package ID %q", m.ID)
	}
	if !packageVersionExpr.MatchString(m.Version) {
		return fmt.Errorf("invalid package version %q", m.Version)
	}
	if m.Type != "" && !supportedPackageTypes[m.Type] {
		return fmt.Errorf("unsupported package type %q", m.Type)
	}
	if m.Download.SHA256 == "" {
		return fmt.Errorf("download sha256 is required for catalog packages")
	}
	if !sha256HexRegex.MatchString(m.Download.SHA256) {
		return fmt.Errorf("download sha256 must be 64 hexadecimal characters")
	}
	u, err := parseDownloadURL(m.Download.URL)
	if err != nil {
		return err
	}
	if u.Scheme != "https" && !isLoopbackHost(u.Hostname()) {
		return fmt.Errorf("catalog downloads must use https: %s", m.Download.URL)
	}
	return nil
}

func parseDownloadURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid download URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("download URL must use http or https: %s", raw)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("download URL is missing a host: %s", raw)
	}
	return u, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (m *Manifest) IsPlatformSupported() bool {
	return m.Platform == NormalizePlatform(runtime.GOOS)
}

func (m *Manifest) IsArchitectureSupported() bool {
	return m.Architecture == NormalizeArch(runtime.GOARCH)
}

// MatchesCurrentPlatform reports whether this build targets the running
// platform and architecture.
func (m *Manifest) MatchesCurrentPlatform() bool {
	return m.IsPlatformSupported() && m.IsArchitectureSupported()
}
