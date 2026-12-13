package pkg

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/version"
)

const (
	// maxDownloadBytes caps a single package download (512 MiB). Development
	// runtimes are large, but this still protects against a hostile server
	// streaming an unbounded body.
	maxDownloadBytes = 512 << 20
	maxRedirects     = 10
)

// Manager downloads and installs packages. It owns the catalog repository and
// the HTTP client used for downloads.
type Manager struct {
	paths  *filesystem.Paths
	log    *logger.Logger
	repo   *Repository
	client *http.Client
}

// ManagerOption customizes a Manager.
type ManagerOption func(*Manager)

// WithHTTPClient injects an HTTP client (used by tests).
func WithHTTPClient(client *http.Client) ManagerOption {
	return func(m *Manager) {
		if client != nil {
			m.client = client
		}
	}
}

func NewManager(paths *filesystem.Paths, log *logger.Logger, opts ...ManagerOption) *Manager {
	m := &Manager{
		paths:  paths,
		log:    log,
		repo:   NewRepository(),
		client: defaultHTTPClient(),
	}
	for _, opt := range opts {
		opt(m)
	}

	// A missing or invalid bundled catalog must never prevent the application
	// from starting; catalog installs simply become unavailable.
	if err := m.LoadBundledCatalog(); err != nil {
		m.logWarn("failed to load bundled package catalog", "error", err)
	}
	return m
}

func (m *Manager) Repository() *Repository {
	return m.repo
}

// Catalog returns the bundled catalog entries for the running platform.
func (m *Manager) Catalog() []*Manifest {
	return m.repo.ForCurrentPlatform()
}

// LoadBundledCatalog loads the catalog compiled into the binary.
func (m *Manager) LoadBundledCatalog() error {
	manifests, err := BundledCatalog()
	if err != nil {
		return err
	}
	m.repo.Replace(manifests)
	return nil
}

// InstallCatalog downloads and installs id at version using the bundled
// catalog entry for the running platform/architecture.
func (m *Manager) InstallCatalog(id, version string) (string, error) {
	id = canonicalServiceID(id)
	version = strings.TrimSpace(version)

	manifest, ok := m.repo.FindCurrent(id, version)
	if !ok {
		if versions := m.repo.Versions(id); len(versions) > 0 {
			return "", fmt.Errorf("package %s %s is not available for %s/%s (available: %s)",
				id, version, runtime.GOOS, runtime.GOARCH, strings.Join(versions, ", "))
		}
		return "", fmt.Errorf("package %s %s is not in the package catalog", id, version)
	}

	if err := m.Install(manifest); err != nil {
		return "", err
	}
	return manifest.Version, nil
}

// Install downloads and installs a catalog manifest. The install target is
// always derived from the package ID and version; manifest install directories
// are ignored so a catalog entry cannot target another package's folder.
func (m *Manager) Install(manifest *Manifest) error {
	if manifest == nil {
		return fmt.Errorf("manifest is required")
	}
	manifest.Normalize()
	if err := manifest.ValidateForCatalog(); err != nil {
		return fmt.Errorf("invalid package manifest: %w", err)
	}

	targetDir, err := m.catalogTarget(manifest.ID, manifest.Version)
	if err != nil {
		return err
	}
	if _, err := os.Stat(targetDir); err == nil {
		return fmt.Errorf("%s version %s is already installed", manifest.ID, manifest.Version)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to inspect install target: %w", err)
	}

	downloadPath, err := m.download(context.Background(), manifest)
	if err != nil {
		return err
	}

	if _, err := m.installPackageArchive(downloadPath, manifest.ID, manifest.Version); err != nil {
		return fmt.Errorf("failed to install package %s: %w", manifest.ID, err)
	}

	m.logInfo("package installed", "id", manifest.ID, "version", manifest.Version)
	return nil
}

// IsInstalled reports whether the package version directory exists on disk.
func (m *Manager) IsInstalled(id, version string) bool {
	target := m.targetDirFor(canonicalServiceID(id), strings.TrimSpace(version))
	if target == "" {
		return false
	}
	info, err := os.Stat(target)
	return err == nil && info.IsDir()
}

// Download fetches the package archive into the download cache and returns its
// path. When the manifest has a checksum the download is verified before it is
// committed to the cache; unverified bytes never reach an install target.
func (m *Manager) Download(manifest *Manifest) (string, error) {
	return m.download(context.Background(), manifest)
}

func (m *Manager) download(ctx context.Context, manifest *Manifest) (string, error) {
	if manifest == nil {
		return "", fmt.Errorf("manifest is required")
	}

	downloadDir := m.paths.CacheDownloads()
	if err := os.MkdirAll(downloadDir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create download directory: %w", err)
	}

	manifest.Normalize()
	checksum := manifest.Download.SHA256
	var filename string
	if checksum != "" {
		filename = checksum + ".zip"
	} else {
		filename = fmt.Sprintf("%s-%s.zip", manifest.ID, manifest.Version)
	}
	destPath := filepath.Join(downloadDir, filename)

	if checksum != "" {
		if _, err := os.Stat(destPath); err == nil {
			if ok, verifyErr := m.VerifyChecksum(destPath, checksum); verifyErr == nil && ok {
				m.logInfo("using cached package download", "id", manifest.ID, "version", manifest.Version)
				return destPath, nil
			}
			// Corrupt cache entry: remove it and download again.
			if removeErr := os.Remove(destPath); removeErr != nil && !os.IsNotExist(removeErr) {
				return "", fmt.Errorf("failed to remove corrupt cached download: %w", removeErr)
			}
		}
	}

	m.logInfo("downloading package", "id", manifest.ID, "version", manifest.Version, "url", manifest.Download.URL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifest.Download.URL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to build download request: %w", err)
	}
	req.Header.Set("User-Agent", "WorkBench/"+version.Version)

	resp, err := m.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to download package %s: %w", manifest.ID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed with status %d for package %s", resp.StatusCode, manifest.ID)
	}
	if resp.ContentLength > maxDownloadBytes {
		return "", fmt.Errorf("package %s is too large: %d bytes", manifest.ID, resp.ContentLength)
	}

	partPath := destPath + ".part"
	// A stale partial file from an interrupted run must never be reused.
	if err := os.Remove(partPath); err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("failed to clear stale partial download: %w", err)
	}

	outFile, err := os.Create(partPath)
	if err != nil {
		return "", fmt.Errorf("failed to create download file %s: %w", partPath, err)
	}

	written, copyErr := io.Copy(outFile, io.LimitReader(resp.Body, maxDownloadBytes+1))
	closeErr := outFile.Close()
	if copyErr != nil {
		_ = os.Remove(partPath)
		return "", fmt.Errorf("failed to write downloaded file %s: %w", partPath, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(partPath)
		return "", fmt.Errorf("failed to finalize downloaded file %s: %w", partPath, closeErr)
	}
	if written > maxDownloadBytes {
		_ = os.Remove(partPath)
		return "", fmt.Errorf("package %s exceeds the maximum download size", manifest.ID)
	}

	if checksum != "" {
		valid, err := m.VerifyChecksum(partPath, checksum)
		if err != nil {
			_ = os.Remove(partPath)
			return "", fmt.Errorf("checksum verification error: %w", err)
		}
		if !valid {
			_ = os.Remove(partPath)
			return "", fmt.Errorf("checksum mismatch for package %s: download rejected", manifest.ID)
		}
	}

	if err := os.Rename(partPath, destPath); err != nil {
		_ = os.Remove(partPath)
		return "", fmt.Errorf("failed to move download into cache: %w", err)
	}

	return destPath, nil
}

func (m *Manager) VerifyChecksum(filePath, expectedSHA256 string) (bool, error) {
	expectedSHA256 = strings.ToLower(strings.TrimSpace(expectedSHA256))
	if expectedSHA256 == "" {
		return true, nil
	}

	file, err := os.Open(filePath)
	if err != nil {
		return false, fmt.Errorf("failed to open file for checksum verification: %w", err)
	}
	defer file.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return false, fmt.Errorf("failed to compute checksum: %w", err)
	}

	actual := fmt.Sprintf("%x", hasher.Sum(nil))
	return actual == expectedSHA256, nil
}

func (m *Manager) Extract(src, dest string) error {
	m.logInfo("extracting package", "src", src, "dest", dest)

	if err := os.MkdirAll(dest, 0o755); err != nil {
		return fmt.Errorf("failed to create extraction directory: %w", err)
	}

	ext := filepath.Ext(src)
	switch ext {
	case ".zip":
		return filesystem.ExtractZip(src, dest)
	default:
		return fmt.Errorf("unsupported archive type: %s", ext)
	}
}

// catalogTarget derives the install directory for a catalog package and
// verifies that it stays inside the managed bin/ or apps/ directories.
func (m *Manager) catalogTarget(id, version string) (string, error) {
	target := m.targetDirFor(id, version)
	if target == "" {
		return "", fmt.Errorf("unsupported package %q", id)
	}
	target = filepath.Clean(target)
	if !withinDir(m.paths.Bin(), target) && !withinDir(m.paths.Apps(), target) {
		return "", fmt.Errorf("install target escapes managed directories: %s", target)
	}
	return target, nil
}

func withinDir(root, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// installTarget resolves a manifest install directory to an absolute path under
// bin/, rejecting empty, absolute or escaping paths so a package can never be
// installed outside the managed bin directory.
func (m *Manager) installTarget(installDir string) (string, error) {
	installDir = strings.TrimSpace(installDir)
	if installDir == "" {
		return "", fmt.Errorf("install directory is required")
	}
	if filepath.IsAbs(installDir) {
		return "", fmt.Errorf("install directory must be relative: %s", installDir)
	}

	binRoot := filepath.Clean(m.paths.Bin())
	targetDir := filepath.Clean(filepath.Join(binRoot, installDir))

	rel, err := filepath.Rel(binRoot, targetDir)
	if err != nil {
		return "", fmt.Errorf("failed to resolve install directory %s: %w", installDir, err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("install directory escapes bin root: %s", installDir)
	}

	return targetDir, nil
}

func defaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			if req.URL.Scheme != "https" && !isLoopbackHost(req.URL.Hostname()) {
				return fmt.Errorf("refusing insecure redirect to %s", req.URL.String())
			}
			return nil
		},
	}
}

func (m *Manager) logInfo(msg string, args ...any) {
	if m.log != nil {
		m.log.Info(logger.CategoryPackage, msg, args...)
	}
}

func (m *Manager) logWarn(msg string, args ...any) {
	if m.log != nil {
		m.log.Warn(logger.CategoryPackage, msg, args...)
	}
}
