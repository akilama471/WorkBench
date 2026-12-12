package php

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/akilama471/WorkBench/internal/config"
)

// INIOptions controls managed directives in php.ini.
type INIOptions struct {
	ErrorLog string
	SMTPHost string
	SMTPPort int
}

const defaultINITemplate = `; Managed by WorkBench
[PHP]
engine = On
short_open_tag = Off
max_execution_time = 120
memory_limit = 256M
upload_max_filesize = 64M
post_max_size = 64M
display_errors = On
log_errors = On
error_log = "{{.ErrorLog}}"
extension_dir = "{{.ExtDir}}"
date.timezone = UTC
cgi.fix_pathinfo = 1
{{.Extensions}}

[mail function]
SMTP = {{.SMTPHost}}
smtp_port = {{.SMTPPort}}
`

// defaultExtensions lists extensions commonly required by local PHP apps (including phpMyAdmin).
// They are enabled only when the matching extension file exists in the PHP ext directory.
var defaultExtensions = []string{
	"curl",
	"fileinfo",
	"gd",
	"intl",
	"mbstring",
	"exif",
	"openssl",
	"pdo_mysql",
	"mysqli",
	"zip",
}

// EnsureINI creates or updates php.ini inside phpDir with WorkBench's managed settings.
func EnsureINI(phpDir string, opts INIOptions) error {
	iniPath := filepath.Join(phpDir, "php.ini")
	if opts.SMTPHost == "" {
		opts.SMTPHost = "127.0.0.1"
	}
	if opts.SMTPPort <= 0 {
		opts.SMTPPort = 1025
	}
	extDir := filepath.ToSlash(filepath.Join(phpDir, "ext"))
	errLog := filepath.ToSlash(opts.ErrorLog)

	if _, err := os.Stat(iniPath); os.IsNotExist(err) {
		devINI := filepath.Join(phpDir, "php.ini-development")
		if data, readErr := os.ReadFile(devINI); readErr == nil {
			if writeErr := os.WriteFile(iniPath, data, 0o644); writeErr != nil {
				return fmt.Errorf("copy php.ini-development: %w", writeErr)
			}
		} else {
			rendered, rErr := config.RenderTemplate("php-ini", defaultINITemplate, struct {
				ErrorLog   string
				ExtDir     string
				SMTPHost   string
				SMTPPort   int
				Extensions string
			}{
				ErrorLog:   errLog,
				ExtDir:     extDir,
				SMTPHost:   opts.SMTPHost,
				SMTPPort:   opts.SMTPPort,
				Extensions: extensionDirectives(phpDir),
			})
			if rErr != nil {
				return rErr
			}
			return config.NewManager().Save(iniPath, rendered)
		}
	}

	data, err := os.ReadFile(iniPath)
	if err != nil {
		return err
	}
	content := string(data)
	content = setINIDirective(content, "extension_dir", fmt.Sprintf(`"%s"`, extDir))
	if errLog != "" {
		content = setINIDirective(content, "log_errors", "On")
		content = setINIDirective(content, "error_log", fmt.Sprintf(`"%s"`, errLog))
	}
	content = setINIDirective(content, "SMTP", opts.SMTPHost)
	content = setINIDirective(content, "smtp_port", fmt.Sprintf("%d", opts.SMTPPort))
	content = setINIDirective(content, "cgi.fix_pathinfo", "1")
	content = ensureExtensions(content, phpDir)

	return config.NewManager().Save(iniPath, []byte(content))
}

func extensionDirectives(phpDir string) string {
	var lines []string
	for _, ext := range defaultExtensions {
		if extFile, ok := resolveExtensionFile(phpDir, ext); ok {
			lines = append(lines, "extension="+extFile)
		}
	}
	return strings.Join(lines, "\n")
}

func ensureExtensions(content, phpDir string) string {
	for _, ext := range defaultExtensions {
		extFile, ok := resolveExtensionFile(phpDir, ext)
		if !ok {
			continue
		}
		content = ensureExtensionDirective(content, ext, extFile)
	}
	return content
}

func ensureExtensionDirective(content, extName, extFile string) string {
	lines := strings.Split(content, "\n")
	found := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !isExtensionLine(trimmed, extName) {
			continue
		}
		found = true
		// Preserve explicit file name if present, but ensure it's enabled.
		if strings.HasPrefix(trimmed, ";") {
			lines[i] = strings.TrimSpace(strings.TrimPrefix(trimmed, ";"))
		}
	}
	if found {
		return strings.Join(lines, "\n")
	}
	// Append missing extension.
	return strings.TrimRight(content, "\n") + "\n" + "extension=" + extFile + "\n"
}

func isExtensionLine(trimmed, extName string) bool {
	clean := strings.TrimSpace(strings.TrimPrefix(trimmed, ";"))
	if !(strings.HasPrefix(strings.ToLower(clean), "extension=") || strings.HasPrefix(strings.ToLower(clean), "extension =")) {
		return false
	}
	parts := strings.SplitN(clean, "=", 2)
	if len(parts) != 2 {
		return false
	}
	val := strings.TrimSpace(parts[1])
	val = strings.Trim(val, "\"'")
	base := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(val), "php_"), ".dll")
	base = strings.TrimSuffix(base, ".so")
	return base == strings.ToLower(extName)
}

func resolveExtensionFile(phpDir, extName string) (string, bool) {
	extDir := filepath.Join(phpDir, "ext")
	candidates := []string{"php_" + extName + ".dll", extName + ".dll", "php_" + extName + ".so", extName + ".so"}
	if runtime.GOOS != "windows" {
		candidates = []string{"php_" + extName + ".so", extName + ".so", "php_" + extName + ".dll", extName + ".dll"}
	}
	for _, name := range candidates {
		if _, err := os.Stat(filepath.Join(extDir, name)); err == nil {
			return name, true
		}
	}
	// If ext dir doesn't exist or file not found, still return platform-default name on Windows
	// only when we can't verify; prefer not to guess. Return false.
	return "", false
}

func setINIDirective(content, key, val string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		clean := strings.TrimSpace(strings.TrimPrefix(trimmed, ";"))
		if strings.HasPrefix(clean, key+" ") || strings.HasPrefix(clean, key+"=") {
			lines[i] = fmt.Sprintf("%s = %s", key, val)
			return strings.Join(lines, "\n")
		}
	}
	return strings.TrimRight(content, "\n") + fmt.Sprintf("\n%s = %s\n", key, val)
}
