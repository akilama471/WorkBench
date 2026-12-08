package site

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/akilama471/WorkBench/internal/config"
	"github.com/akilama471/WorkBench/internal/database"
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/ssl"
)

// Site represents a local virtual host backed by Apache or Nginx.
type Site struct {
	ID           int64
	Name         string
	Domain       string
	DocumentRoot string
	ProjectID    int64
	WebServer    string // "apache" or "nginx"
	PHPVersion   string
	SSLEnabled   bool
	Aliases      []string
}

// Manager persists virtual sites and renders Apache/Nginx vhost configs.
type Manager struct {
	paths *filesystem.Paths
	db    *database.Database
	ssl   *ssl.Manager
	cfg   *config.Manager
}

// NewManager creates a Site Manager.
func NewManager(paths *filesystem.Paths, db *database.Database, sslMgr *ssl.Manager) *Manager {
	return &Manager{
		paths: paths,
		db:    db,
		ssl:   sslMgr,
		cfg:   config.NewManager(),
	}
}

// Add registers a site, ensures SSL certificates if enabled, renders its
// virtual host file, and persists it in SQLite.
func (m *Manager) Add(s *Site) error {
	if s == nil {
		return fmt.Errorf("site is required")
	}
	s.Domain = strings.TrimSpace(strings.ToLower(s.Domain))
	if s.Domain == "" {
		return fmt.Errorf("domain is required")
	}
	if !strings.Contains(s.Domain, ".") {
		s.Domain += ".test"
	}
	if s.WebServer == "" {
		s.WebServer = "apache"
	}
	if s.WebServer != "apache" && s.WebServer != "nginx" {
		return fmt.Errorf("unsupported web server %q (want apache or nginx)", s.WebServer)
	}
	if s.Name == "" {
		s.Name = strings.TrimSuffix(s.Domain, filepath.Ext(s.Domain))
	}
	if s.DocumentRoot == "" {
		return fmt.Errorf("document root is required")
	}

	var pair *ssl.CertPair
	if s.SSLEnabled && m.ssl != nil {
		var err error
		pair, err = m.ssl.EnsureSiteCert(s.Domain, s.Aliases)
		if err != nil {
			return fmt.Errorf("ensure SSL cert for %s: %w", s.Domain, err)
		}
	}

	if err := m.renderVhost(s, pair, 80, 443, 9000); err != nil {
		return err
	}

	if m.db != nil {
		aliases := strings.Join(s.Aliases, ",")
		res, err := m.db.DB().Exec(`
			INSERT INTO sites (name, domain, document_root, project_id, web_server, php_version, ssl_enabled, aliases)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(domain) DO UPDATE SET
				name=excluded.name,
				document_root=excluded.document_root,
				web_server=excluded.web_server,
				php_version=excluded.php_version,
				ssl_enabled=excluded.ssl_enabled,
				aliases=excluded.aliases
		`, s.Name, s.Domain, s.DocumentRoot, s.ProjectID, s.WebServer, s.PHPVersion, boolInt(s.SSLEnabled), aliases)
		if err != nil {
			return fmt.Errorf("save site %s: %w", s.Domain, err)
		}
		if id, err := res.LastInsertId(); err == nil && id > 0 {
			s.ID = id
		}
	}
	return nil
}

// List returns all configured sites.
func (m *Manager) List() ([]*Site, error) {
	if m.db == nil {
		return nil, nil
	}
	rows, err := m.db.DB().Query(`
		SELECT id, name, domain, document_root, COALESCE(project_id, 0), web_server, COALESCE(php_version, ''), ssl_enabled, COALESCE(aliases, '')
		FROM sites ORDER BY domain ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Site
	for rows.Next() {
		var s Site
		var sslInt int
		var aliases string
		if err := rows.Scan(&s.ID, &s.Name, &s.Domain, &s.DocumentRoot, &s.ProjectID, &s.WebServer, &s.PHPVersion, &sslInt, &aliases); err != nil {
			return nil, err
		}
		s.SSLEnabled = sslInt != 0
		if aliases != "" {
			s.Aliases = strings.Split(aliases, ",")
		}
		out = append(out, &s)
	}
	return out, rows.Err()
}

// Remove deletes a site's vhost file and database record.
func (m *Manager) Remove(domain string) error {
	domain = strings.TrimSpace(strings.ToLower(domain))
	if domain == "" {
		return fmt.Errorf("domain is required")
	}

	_ = os.Remove(filepath.Join(m.paths.ApacheConfig(), "sites-enabled", domain+".conf"))
	_ = os.Remove(filepath.Join(m.paths.NginxConfig(), "sites", domain+".conf"))

	if m.db != nil {
		res, err := m.db.DB().Exec(`DELETE FROM sites WHERE domain = ?`, domain)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sql.ErrNoRows
		}
	}
	return nil
}

// Domains returns all domains + aliases across configured sites (for hosts sync).
func (m *Manager) Domains() ([]string, error) {
	sites, err := m.List()
	if err != nil {
		return nil, err
	}
	var domains []string
	for _, s := range sites {
		domains = append(domains, s.Domain)
		domains = append(domains, s.Aliases...)
	}
	return domains, nil
}

const apacheVhostTmpl = `# Managed by WorkBench
<VirtualHost *:{{.HTTPPort}}>
    ServerName {{.Domain}}
{{- if .ServerAlias}}
    ServerAlias {{.ServerAlias}}
{{- end}}
    DocumentRoot "{{.DocRoot}}"
    DirectoryIndex index.php index.html
    <Directory "{{.DocRoot}}">
        Options Indexes FollowSymLinks
        AllowOverride All
        Require all granted
    </Directory>
    <FilesMatch "\.php$">
        SetHandler "proxy:fcgi://127.0.0.1:{{.FCGIPort}}/"
    </FilesMatch>
</VirtualHost>
{{- if .SSLEnabled}}

<VirtualHost *:{{.HTTPSPort}}>
    ServerName {{.Domain}}
{{- if .ServerAlias}}
    ServerAlias {{.ServerAlias}}
{{- end}}
    DocumentRoot "{{.DocRoot}}"
    DirectoryIndex index.php index.html
    SSLEngine on
    SSLCertificateFile "{{.CertPath}}"
    SSLCertificateKeyFile "{{.KeyPath}}"
    <Directory "{{.DocRoot}}">
        Options Indexes FollowSymLinks
        AllowOverride All
        Require all granted
    </Directory>
    <FilesMatch "\.php$">
        SetHandler "proxy:fcgi://127.0.0.1:{{.FCGIPort}}/"
    </FilesMatch>
</VirtualHost>
{{- end}}
`

const nginxVhostTmpl = `# Managed by WorkBench
server {
    listen {{.HTTPPort}};
    server_name {{.ServerNames}};
    root "{{.DocRoot}}";
    index index.php index.html index.htm;

    location / {
        try_files $uri $uri/ /index.php?$query_string;
    }

    location ~ \.php$ {
        fastcgi_pass 127.0.0.1:{{.FCGIPort}};
        fastcgi_index index.php;
        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
        include "{{.FastCGIParams}}";
    }
}
{{- if .SSLEnabled}}

server {
    listen {{.HTTPSPort}} ssl;
    server_name {{.ServerNames}};
    root "{{.DocRoot}}";
    index index.php index.html index.htm;

    ssl_certificate "{{.CertPath}}";
    ssl_certificate_key "{{.KeyPath}}";

    location / {
        try_files $uri $uri/ /index.php?$query_string;
    }

    location ~ \.php$ {
        fastcgi_pass 127.0.0.1:{{.FCGIPort}};
        fastcgi_index index.php;
        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
        include "{{.FastCGIParams}}";
    }
}
{{- end}}
`

func (m *Manager) renderVhost(s *Site, pair *ssl.CertPair, httpPort, httpsPort, fcgiPort int) error {
	var certPath, keyPath string
	if pair != nil {
		certPath = filepath.ToSlash(pair.CertPath)
		keyPath = filepath.ToSlash(pair.KeyPath)
	}
	sslOn := s.SSLEnabled && certPath != "" && keyPath != ""

	if s.WebServer == "nginx" {
		names := append([]string{s.Domain}, s.Aliases...)
		fcgiParams := filepath.ToSlash(filepath.Join(m.paths.NginxConfig(), "fastcgi_params"))
		data, err := config.RenderTemplate("nginx-vhost", nginxVhostTmpl, struct {
			HTTPPort      int
			HTTPSPort     int
			FCGIPort      int
			ServerNames   string
			DocRoot       string
			SSLEnabled    bool
			CertPath      string
			KeyPath       string
			FastCGIParams string
		}{
			HTTPPort:      httpPort,
			HTTPSPort:     httpsPort,
			FCGIPort:      fcgiPort,
			ServerNames:   strings.Join(names, " "),
			DocRoot:       filepath.ToSlash(s.DocumentRoot),
			SSLEnabled:    sslOn,
			CertPath:      certPath,
			KeyPath:       keyPath,
			FastCGIParams: fcgiParams,
		})
		if err != nil {
			return err
		}
		dest := filepath.Join(m.paths.NginxConfig(), "sites", s.Domain+".conf")
		return m.cfg.Save(dest, data)
	}

	data, err := config.RenderTemplate("apache-vhost", apacheVhostTmpl, struct {
		HTTPPort    int
		HTTPSPort   int
		FCGIPort    int
		Domain      string
		ServerAlias string
		DocRoot     string
		SSLEnabled  bool
		CertPath    string
		KeyPath     string
	}{
		HTTPPort:    httpPort,
		HTTPSPort:   httpsPort,
		FCGIPort:    fcgiPort,
		Domain:      s.Domain,
		ServerAlias: strings.Join(s.Aliases, " "),
		DocRoot:     filepath.ToSlash(s.DocumentRoot),
		SSLEnabled:  sslOn,
		CertPath:    certPath,
		KeyPath:     keyPath,
	})
	if err != nil {
		return err
	}
	dest := filepath.Join(m.paths.ApacheConfig(), "sites-enabled", s.Domain+".conf")
	return m.cfg.Save(dest, data)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
