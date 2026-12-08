package phpmyadmin

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"github.com/akilama471/WorkBench/internal/config"
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/service/common"
	"github.com/akilama471/WorkBench/internal/site"
)

// Tool manages the phpMyAdmin web application under apps/phpmyadmin/<version>.
type Tool struct {
	paths *filesystem.Paths
	sites *site.Manager
}

// NewTool creates a phpMyAdmin tool manager.
func NewTool(paths *filesystem.Paths, sites *site.Manager) *Tool {
	return &Tool{paths: paths, sites: sites}
}

// InstallDir returns the active phpMyAdmin installation directory, or "" if not installed.
func (t *Tool) InstallDir() string {
	dir, _ := common.ResolveBinDir(t.paths.PhpMyAdminDir(), "index.php")
	if _, err := os.Stat(filepath.Join(dir, "index.php")); err == nil {
		return dir
	}
	return ""
}

// IsInstalled reports whether phpMyAdmin is installed.
func (t *Tool) IsInstalled() bool {
	return t.InstallDir() != ""
}

const configTmpl = `<?php
declare(strict_types=1);

$cfg['blowfish_secret'] = '{{.Secret}}';

$i = 0;
$i++;
$cfg['Servers'][$i]['auth_type'] = 'cookie';
$cfg['Servers'][$i]['host'] = '127.0.0.1';
$cfg['Servers'][$i]['port'] = '{{.DBPort}}';
$cfg['Servers'][$i]['compress'] = false;
$cfg['Servers'][$i]['AllowNoPassword'] = true;
`

// Configure generates config.inc.php pointing at dbPort and registers the
// phpmyadmin.test site on webServer ("apache" or "nginx").
func (t *Tool) Configure(dbPort int, webServer string, sslEnabled bool) error {
	dir := t.InstallDir()
	if dir == "" {
		return fmt.Errorf("phpMyAdmin is not installed in %s", t.paths.PhpMyAdminDir())
	}
	if dbPort <= 0 {
		dbPort = 3306
	}
	if webServer == "" {
		webServer = "apache"
	}

	secretBytes := make([]byte, 16)
	if _, err := rand.Read(secretBytes); err != nil {
		return fmt.Errorf("generate blowfish secret: %w", err)
	}
	data, err := config.RenderTemplate("phpmyadmin-config", configTmpl, struct {
		Secret string
		DBPort int
	}{
		Secret: hex.EncodeToString(secretBytes),
		DBPort: dbPort,
	})
	if err != nil {
		return err
	}
	if err := config.NewManager().Save(filepath.Join(dir, "config.inc.php"), data); err != nil {
		return err
	}

	if t.sites != nil {
		return t.sites.Add(&site.Site{
			Name:         "phpMyAdmin",
			Domain:       "phpmyadmin.test",
			DocumentRoot: dir,
			WebServer:    webServer,
			SSLEnabled:   sslEnabled,
		})
	}
	return nil
}
