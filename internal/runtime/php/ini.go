package php

import (
	"fmt"
	"os"
	"path/filepath"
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

[mail function]
SMTP = {{.SMTPHost}}
smtp_port = {{.SMTPPort}}
`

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
				ErrorLog string
				ExtDir   string
				SMTPHost string
				SMTPPort int
			}{
				ErrorLog: errLog,
				ExtDir:   extDir,
				SMTPHost: opts.SMTPHost,
				SMTPPort: opts.SMTPPort,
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

	return config.NewManager().Save(iniPath, []byte(content))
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
