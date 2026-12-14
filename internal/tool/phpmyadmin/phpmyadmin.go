package phpmyadmin

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/akilama471/WorkBench/internal/config"
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/service/common"
	"github.com/akilama471/WorkBench/internal/site"
)

const (
	defaultDBPort   = 3306
	defaultFCGIPort = 9000
	defaultAlias    = "/phpmyadmin"
	siteName        = "phpMyAdmin"
	siteDomain      = "phpmyadmin.test"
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

// Configure generates config.inc.php, registers the phpmyadmin.test site, and
// writes a localhost path-alias so phpMyAdmin is reachable via both
// http://phpmyadmin.test and http://localhost/phpmyadmin.
func (t *Tool) Configure(dbPort int, webServer string, sslEnabled bool) error {
	dir := t.InstallDir()
	if dir == "" {
		return fmt.Errorf("phpMyAdmin is not installed in %s", t.paths.PhpMyAdminDir())
	}
	if dbPort <= 0 {
		dbPort = defaultDBPort
	}
	webServer = strings.ToLower(strings.TrimSpace(webServer))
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

	if err := t.writeWebServerAlias(dir, webServer); err != nil {
		return err
	}

	if t.sites != nil {
		return t.sites.Add(&site.Site{
			Name:         siteName,
			Domain:       siteDomain,
			DocumentRoot: dir,
			WebServer:    webServer,
			SSLEnabled:   sslEnabled,
		})
	}
	return nil
}

const apacheAliasTmpl = `# Managed by WorkBench (phpMyAdmin localhost alias)
Alias "{{.Alias}}" "{{.DocRoot}}"

<Directory "{{.DocRoot}}">
    Options Indexes FollowSymLinks
    AllowOverride All
    Require all granted
    DirectoryIndex index.php index.html
</Directory>
`

const nginxAliasTmpl = `# Managed by WorkBench (phpMyAdmin localhost alias)
location = {{.Alias}} {
    return 301 {{.Alias}}/;
}

location ^~ {{.Alias}}/ {
    alias "{{.DocRoot}}/";
    index index.php index.html;

    location ~ \.php$ {
        fastcgi_pass   127.0.0.1:{{.FCGIPort}};
        fastcgi_index  index.php;
        include        "{{.FastCGIParams}}";
        fastcgi_param  SCRIPT_FILENAME $request_filename;
    }
}
`

func (t *Tool) writeWebServerAlias(docRoot, webServer string) error {
	cfgMgr := config.NewManager()
	slashDocRoot := filepath.ToSlash(docRoot)

	switch webServer {
	case "nginx":
		fcgiParams := filepath.ToSlash(filepath.Join(t.paths.NginxConfig(), "fastcgi_params"))
		if _, err := os.Stat(fcgiParams); err != nil {
			// Fall back to the expected path next to nginx.conf; the nginx
			// service will also create one on prepare.
			fcgiParams = filepath.ToSlash(filepath.Join(t.paths.NginxConfig(), "fastcgi_params"))
		}
		rendered, err := config.RenderTemplate("phpmyadmin-nginx-alias", nginxAliasTmpl, struct {
			Alias         string
			DocRoot       string
			FCGIPort      int
			FastCGIParams string
		}{
			Alias:         defaultAlias,
			DocRoot:       slashDocRoot,
			FCGIPort:      defaultFCGIPort,
			FastCGIParams: fcgiParams,
		})
		if err != nil {
			return err
		}
		dest := filepath.Join(t.paths.NginxConfig(), "conf.d", "phpmyadmin.conf")
		if err := cfgMgr.Save(dest, rendered); err != nil {
			return fmt.Errorf("write nginx phpMyAdmin alias: %w", err)
		}
		return ensureNginxAliasInclude(t.paths.NginxConfig(), filepath.ToSlash(dest))
	default:
		rendered, err := config.RenderTemplate("phpmyadmin-apache-alias", apacheAliasTmpl, struct {
			Alias   string
			DocRoot string
		}{
			Alias:   defaultAlias,
			DocRoot: slashDocRoot,
		})
		if err != nil {
			return err
		}
		dest := filepath.Join(t.paths.ApacheConfig(), "conf.d", "phpmyadmin-alias.conf")
		if err := cfgMgr.Save(dest, rendered); err != nil {
			return fmt.Errorf("write apache phpMyAdmin alias: %w", err)
		}
		return nil
	}
}

func ensureNginxAliasInclude(nginxConfigDir, includePath string) error {
	confPath := filepath.Join(nginxConfigDir, "nginx.conf")
	data, err := os.ReadFile(confPath)
	if err != nil {
		if os.IsNotExist(err) {
			// Config will be generated on nginx start; nothing to patch yet.
			return nil
		}
		return fmt.Errorf("read nginx config: %w", err)
	}
	content := string(data)
	if strings.Contains(content, includePath) || strings.Contains(content, "phpmyadmin.conf") {
		return nil
	}
	includeLine := fmt.Sprintf("        include \"%s\";", includePath)
	// Insert inside the default localhost server block before the first location.
	marker := "        location / {"
	if strings.Contains(content, marker) {
		updated := strings.Replace(content, marker, includeLine+"\n"+marker, 1)
		return config.NewManager().Save(confPath, []byte(updated))
	}
	return nil
}
