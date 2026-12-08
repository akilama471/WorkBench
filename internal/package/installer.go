package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
)

var versionRegex = regexp.MustCompile(`\b(\d+\.\d+(?:\.\d+)?)\b`)

// InstallLocalZip extracts a local ZIP archive for a supported service/runtime/tool
// and installs it to application-root/bin/<service>/<version>/ (or apps/phpmyadmin/<version>/).
func (m *Manager) InstallLocalZip(serviceType, zipPath string) (string, error) {
	svc := strings.ToLower(strings.TrimSpace(serviceType))
	if svc == "httpd" {
		svc = "apache"
	}
	switch svc {
	case "apache", "nginx", "mariadb", "mysql", "mailpit", "php", "node", "python", "phpmyadmin":
	default:
		return "", fmt.Errorf("unsupported service type '%s': expected apache, nginx, mariadb, mysql, mailpit, php, node, python, or phpmyadmin", serviceType)
	}

	zipAbs, err := filepath.Abs(zipPath)
	if err != nil {
		return "", fmt.Errorf("invalid zip path: %w", err)
	}

	info, err := os.Stat(zipAbs)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("zip file not found: %s", zipPath)
	}

	// Fail early if version is already installed (guessed from zip name)
	if guessVersion := detectServiceVersion(svc, zipAbs, ""); guessVersion != "" {
		if checkDir := m.targetDirFor(svc, guessVersion); checkDir != "" {
			if _, err := os.Stat(checkDir); err == nil {
				return "", fmt.Errorf("validation failed: version %s is already installed", guessVersion)
			}
		}
	}

	tempExtractDir := filepath.Join(m.paths.CacheExtract(), fmt.Sprintf("%s-install-%d", svc, time.Now().UnixNano()))
	defer os.RemoveAll(tempExtractDir)

	m.log.Info(logger.CategoryPackage, "extracting zip archive", "service", svc, "zip", zipAbs)
	if err := filesystem.ExtractZip(zipAbs, tempExtractDir); err != nil {
		return "", fmt.Errorf("failed to extract zip archive: %w", err)
	}

	sourceDir := unwrapSingleRootFolder(tempExtractDir)

	if err := validateExtractedService(svc, sourceDir); err != nil {
		return "", fmt.Errorf("validation failed for extracted zip: %w", err)
	}

	version := detectServiceVersion(svc, zipAbs, sourceDir)
	targetDir := m.targetDirFor(svc, version)

	if err := os.MkdirAll(filepath.Dir(targetDir), 0o755); err != nil {
		return "", fmt.Errorf("failed to create target bin directory: %w", err)
	}

	if _, err := os.Stat(targetDir); err == nil {
		return "", fmt.Errorf("validation failed: version %s is already installed", version)
	}

	m.log.Info(logger.CategoryPackage, "installing package to bin directory", "service", svc, "version", version, "target", targetDir)
	if err := filesystem.MoveOrCopyDir(sourceDir, targetDir); err != nil {
		return "", fmt.Errorf("failed to move extracted files to target directory %s: %w", targetDir, err)
	}

	if err := m.postInstallSetup(svc, targetDir); err != nil {
		m.log.Warn(logger.CategoryPackage, "post-installation setup warning", "service", svc, "error", err)
	}

	m.log.Info(logger.CategoryPackage, "package installed successfully", "service", svc, "version", version)
	return version, nil
}

func unwrapSingleRootFolder(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return dir
	}

	var dirs []os.DirEntry
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry)
		}
	}

	if len(dirs) == 1 {
		return filepath.Join(dir, dirs[0].Name())
	}

	return dir
}

func detectServiceVersion(svc, zipPath, sourceDir string) string {
	zipName := filepath.Base(zipPath)
	if match := versionRegex.FindString(zipName); match != "" {
		return match
	}

	sourceName := filepath.Base(sourceDir)
	if match := versionRegex.FindString(sourceName); match != "" {
		return match
	}

	switch svc {
	case "apache":
		return "2.4.63"
	case "nginx":
		return "1.27.3"
	case "mariadb":
		return "11.7.2"
	case "mysql":
		return "8.0.36"
	case "mailpit":
		return "1.21.0"
	case "php":
		return "8.3.30"
	case "node":
		return "22.0.0"
	case "python":
		return "3.12.0"
	case "phpmyadmin":
		return "5.2.1"
	default:
		return "1.0.0"
	}
}

func fileExistsWithoutExt(dir, name string) bool {
	if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, name+".exe")); err == nil {
		return true
	}
	return false
}

func validateExtractedService(svc, sourceDir string) error {
	switch svc {
	case "apache":
		if !fileExistsWithoutExt(filepath.Join(sourceDir, "bin"), "httpd") {
			return fmt.Errorf("missing httpd executable in bin/ folder")
		}
	case "nginx":
		if !fileExistsWithoutExt(sourceDir, "nginx") && !fileExistsWithoutExt(filepath.Join(sourceDir, "sbin"), "nginx") {
			return fmt.Errorf("missing nginx executable in root or sbin/ folder")
		}
	case "mariadb":
		if !fileExistsWithoutExt(filepath.Join(sourceDir, "bin"), "mariadbd") && !fileExistsWithoutExt(filepath.Join(sourceDir, "bin"), "mysqld") {
			return fmt.Errorf("missing mariadbd or mysqld executable in bin/ folder")
		}
	case "mysql":
		if !fileExistsWithoutExt(filepath.Join(sourceDir, "bin"), "mysqld") {
			return fmt.Errorf("missing mysqld executable in bin/ folder")
		}
	case "mailpit":
		if !fileExistsWithoutExt(sourceDir, "mailpit") {
			return fmt.Errorf("missing mailpit executable in root directory")
		}
	case "php":
		if !fileExistsWithoutExt(sourceDir, "php") {
			return fmt.Errorf("missing php executable in root directory")
		}
	case "node":
		if !fileExistsWithoutExt(sourceDir, "node") && !fileExistsWithoutExt(filepath.Join(sourceDir, "bin"), "node") {
			return fmt.Errorf("missing node executable in root or bin/ folder")
		}
	case "python":
		if !fileExistsWithoutExt(sourceDir, "python") && !fileExistsWithoutExt(sourceDir, "python3") && !fileExistsWithoutExt(filepath.Join(sourceDir, "bin"), "python3") {
			return fmt.Errorf("missing python executable in root or bin/ folder")
		}
	case "phpmyadmin":
		if _, err := os.Stat(filepath.Join(sourceDir, "index.php")); err != nil {
			return fmt.Errorf("missing index.php in phpMyAdmin root directory")
		}
	}
	return nil
}

func (m *Manager) targetDirFor(svc, version string) string {
	switch svc {
	case "apache":
		return m.paths.ApacheBin(version)
	case "nginx":
		return m.paths.NginxBin(version)
	case "mariadb":
		return m.paths.MariaDBBin(version)
	case "mysql":
		return m.paths.MySQLBin(version)
	case "mailpit":
		return m.paths.MailpitBin(version)
	case "php":
		return m.paths.PHPBin(version)
	case "node":
		return m.paths.NodeBin(version)
	case "python":
		return m.paths.PythonBin(version)
	case "phpmyadmin":
		return filepath.Join(m.paths.PhpMyAdminDir(), version)
	default:
		return ""
	}
}

func (m *Manager) postInstallSetup(svc, targetDir string) error {
	switch svc {
	case "php":
		phpIni := filepath.Join(targetDir, "php.ini")
		if _, err := os.Stat(phpIni); os.IsNotExist(err) {
			devIni := filepath.Join(targetDir, "php.ini-development")
			prodIni := filepath.Join(targetDir, "php.ini-production")
			if _, err := os.Stat(devIni); err == nil {
				data, _ := os.ReadFile(devIni)
				os.WriteFile(phpIni, data, 0o644)
			} else if _, err := os.Stat(prodIni); err == nil {
				data, _ := os.ReadFile(prodIni)
				os.WriteFile(phpIni, data, 0o644)
			}
		}
	case "apache":
		os.MkdirAll(filepath.Join(targetDir, "logs"), 0o755)
	case "nginx":
		os.MkdirAll(filepath.Join(targetDir, "logs"), 0o755)
		os.MkdirAll(filepath.Join(targetDir, "temp"), 0o755)
	case "mariadb", "mysql":
		os.MkdirAll(filepath.Join(targetDir, "data"), 0o755)
	}
	return nil
}
