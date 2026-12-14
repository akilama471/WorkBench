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

// Ports holds the HTTP, HTTPS, and FastCGI ports used when rendering a vhost.
type Ports struct {
	HTTP  int
	HTTPS int
	FCGI  int
}

// Site represents a local virtual host backed by Apache or Nginx.
type Site struct {
	ID              int64
	Name            string
	Domain          string
	DocumentRoot    string
	ProjectID       int64
	WebServer       string // "apache" or "nginx"
	PHPVersion      string
	SSLEnabled      bool
	Aliases         []string
	ExtraDirectives string
}

// Manager persists virtual sites and renders Apache/Nginx vhost configs.
type Manager struct {
	paths        *filesystem.Paths
	db           *database.Database
	ssl          *ssl.Manager
	cfg          *config.Manager
	portResolver func(webServer, phpVersion string) Ports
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

// SetPortResolver configures how vhost rendering resolves HTTP, HTTPS, and FCGI ports.
func (m *Manager) SetPortResolver(fn func(webServer, phpVersion string) Ports) {
	m.portResolver = fn
}

func (m *Manager) resolvePorts(webServer, phpVersion string) Ports {
	p := Ports{HTTP: 80, HTTPS: 443, FCGI: 9000}
	if m.portResolver != nil {
		got := m.portResolver(webServer, phpVersion)
		if got.HTTP > 0 {
			p.HTTP = got.HTTP
		}
		if got.HTTPS > 0 {
			p.HTTPS = got.HTTPS
		}
		if got.FCGI > 0 {
			p.FCGI = got.FCGI
		}
	}
	return p
}

// VhostPath returns the rendered virtual host file path for a web server and domain.
func (m *Manager) VhostPath(webServer, domain string) string {
	domain = strings.TrimSpace(strings.ToLower(domain))
	if webServer == "nginx" {
		return filepath.Join(m.paths.NginxConfig(), "sites", domain+".conf")
	}
	return filepath.Join(m.paths.ApacheConfig(), "sites-enabled", domain+".conf")
}

// ValidateDomain checks that a domain is a valid local hostname without path traversal.
func ValidateDomain(domain string) error {
	d := strings.TrimSpace(strings.ToLower(domain))
	if d == "" {
		return fmt.Errorf("domain is required")
	}
	if len(d) > 253 {
		return fmt.Errorf("domain %q exceeds 253 characters", d)
	}
	if strings.ContainsAny(d, " \t\r\n/\\:*?\"<>|") {
		return fmt.Errorf("domain %q contains invalid characters", d)
	}
	labels := strings.Split(d, ".")
	for _, lbl := range labels {
		if len(lbl) == 0 || len(lbl) > 63 {
			return fmt.Errorf("invalid label in domain %q", d)
		}
		if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
			return fmt.Errorf("invalid label %q in domain %q", lbl, d)
		}
		for i := 0; i < len(lbl); i++ {
			c := lbl[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return fmt.Errorf("invalid character %q in domain %q", c, d)
			}
		}
	}
	return nil
}

// ValidateExtraDirectives performs basic structural checks on user-supplied vhost directives.
func ValidateExtraDirectives(webServer, extra string) error {
	if strings.TrimSpace(extra) == "" {
		return nil
	}
	if webServer == "nginx" {
		depth := 0
		inSingle := false
		inDouble := false
		inComment := false
		for i := 0; i < len(extra); i++ {
			c := extra[i]
			if inComment {
				if c == '\n' {
					inComment = false
				}
				continue
			}
			if !inSingle && !inDouble {
				if c == '#' {
					inComment = true
					continue
				}
				if c == '\'' {
					inSingle = true
					continue
				}
				if c == '"' {
					inDouble = true
					continue
				}
				if c == '{' {
					depth++
				} else if c == '}' {
					depth--
					if depth < 0 {
						return fmt.Errorf("nginx directives have an unexpected closing '}'")
					}
				}
			} else {
				if c == '\\' && i+1 < len(extra) {
					i++
					continue
				}
				if inSingle && c == '\'' {
					inSingle = false
				} else if inDouble && c == '"' {
					inDouble = false
				}
			}
		}
		if depth != 0 {
			return fmt.Errorf("nginx directives have unbalanced braces")
		}
		return nil
	}

	lower := strings.ToLower(extra)
	if strings.Contains(lower, "<virtualhost") || strings.Contains(lower, "</virtualhost") {
		return fmt.Errorf("apache extra directives cannot contain <VirtualHost> tags")
	}
	return nil
}

func normalizeSite(s *Site) error {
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
	if err := ValidateDomain(s.Domain); err != nil {
		return err
	}
	s.WebServer = strings.TrimSpace(strings.ToLower(s.WebServer))
	if s.WebServer == "" {
		s.WebServer = "apache"
	}
	if s.WebServer != "apache" && s.WebServer != "nginx" {
		return fmt.Errorf("unsupported web server %q (want apache or nginx)", s.WebServer)
	}
	if s.Name == "" {
		s.Name = strings.TrimSuffix(s.Domain, filepath.Ext(s.Domain))
	}
	if strings.TrimSpace(s.DocumentRoot) == "" {
		return fmt.Errorf("document root is required")
	}

	var cleanAliases []string
	for _, a := range s.Aliases {
		a = strings.TrimSpace(strings.ToLower(a))
		if a == "" {
			continue
		}
		if !strings.Contains(a, ".") {
			a += ".test"
		}
		if err := ValidateDomain(a); err != nil {
			return fmt.Errorf("alias %q: %w", a, err)
		}
		cleanAliases = append(cleanAliases, a)
	}
	s.Aliases = cleanAliases

	if err := ValidateExtraDirectives(s.WebServer, s.ExtraDirectives); err != nil {
		return err
	}
	return nil
}

// Add registers a site, ensures SSL certificates if enabled, renders its
// virtual host file, and persists it in SQLite.
func (m *Manager) Add(s *Site) error {
	rollback, err := m.PrepareVhost(s)
	if err != nil {
		return err
	}
	if err := m.SaveRecord(s); err != nil {
		_ = rollback()
		return err
	}
	return nil
}

// PrepareVhost validates s, ensures SSL certs, backs up any existing/old vhost files,
// removes stale vhost files if domain or web server changed, and renders the new vhost.
// Callers should run server config tests and then either call SaveRecord(s) or rollback().
func (m *Manager) PrepareVhost(s *Site) (func() error, error) {
	if err := normalizeSite(s); err != nil {
		return nil, err
	}

	var prev *Site
	if m.db != nil {
		if s.ProjectID > 0 {
			prev, _ = m.GetByProject(s.ProjectID)
		}
		if prev == nil && s.ID > 0 {
			prev, _ = m.GetByID(s.ID)
		}
	}

	newPath := m.VhostPath(s.WebServer, s.Domain)
	var oldPath string
	if prev != nil {
		s.ID = prev.ID
		oldPath = m.VhostPath(prev.WebServer, prev.Domain)
	}

	type fileSnapshot struct {
		path    string
		existed bool
		content []byte
	}
	var snapshots []fileSnapshot
	capture := func(p string) error {
		for _, snap := range snapshots {
			if snap.path == p {
				return nil
			}
		}
		data, err := os.ReadFile(p)
		if err != nil {
			if os.IsNotExist(err) {
				snapshots = append(snapshots, fileSnapshot{path: p, existed: false})
				return nil
			}
			return fmt.Errorf("read existing vhost %s: %w", p, err)
		}
		if err := m.cfg.Backup(p); err != nil {
			return fmt.Errorf("backup vhost %s: %w", p, err)
		}
		snapshots = append(snapshots, fileSnapshot{path: p, existed: true, content: data})
		return nil
	}

	if oldPath != "" && oldPath != newPath {
		if err := capture(oldPath); err != nil {
			return nil, err
		}
	}
	if err := capture(newPath); err != nil {
		return nil, err
	}

	rollback := func() error {
		var firstErr error
		for _, snap := range snapshots {
			if snap.existed {
				if err := m.cfg.Save(snap.path, snap.content); err != nil && firstErr == nil {
					firstErr = err
				}
			} else {
				if err := os.Remove(snap.path); err != nil && !os.IsNotExist(err) && firstErr == nil {
					firstErr = err
				}
			}
		}
		return firstErr
	}

	if oldPath != "" && oldPath != newPath {
		if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
			return rollback, fmt.Errorf("remove old vhost %s: %w", oldPath, err)
		}
	}

	var pair *ssl.CertPair
	if s.SSLEnabled && m.ssl != nil {
		var err error
		pair, err = m.ssl.EnsureSiteCert(s.Domain, s.Aliases)
		if err != nil {
			_ = rollback()
			return nil, fmt.Errorf("ensure SSL cert for %s: %w", s.Domain, err)
		}
	}

	ports := m.resolvePorts(s.WebServer, s.PHPVersion)
	if err := m.renderVhost(s, pair, ports.HTTP, ports.HTTPS, ports.FCGI); err != nil {
		_ = rollback()
		return nil, err
	}

	return rollback, nil
}

// SaveRecord persists the site record in SQLite.
func (m *Manager) SaveRecord(s *Site) error {
	if m.db == nil {
		return nil
	}
	aliases := strings.Join(s.Aliases, ",")
	if s.ID > 0 {
		_, err := m.db.DB().Exec(`
			UPDATE sites
			SET name = ?, domain = ?, document_root = ?, project_id = ?, web_server = ?,
			    php_version = ?, ssl_enabled = ?, aliases = ?, extra_directives = ?,
			    updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, s.Name, s.Domain, s.DocumentRoot, nullableInt(s.ProjectID), s.WebServer,
			s.PHPVersion, boolInt(s.SSLEnabled), aliases, s.ExtraDirectives, s.ID)
		if err != nil {
			return fmt.Errorf("update site %s: %w", s.Domain, err)
		}
		return nil
	}

	res, err := m.db.DB().Exec(`
		INSERT INTO sites (name, domain, document_root, project_id, web_server, php_version, ssl_enabled, aliases, extra_directives, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(domain) DO UPDATE SET
			name=excluded.name,
			document_root=excluded.document_root,
			project_id=COALESCE(excluded.project_id, sites.project_id),
			web_server=excluded.web_server,
			php_version=excluded.php_version,
			ssl_enabled=excluded.ssl_enabled,
			aliases=excluded.aliases,
			extra_directives=excluded.extra_directives,
			updated_at=CURRENT_TIMESTAMP
	`, s.Name, s.Domain, s.DocumentRoot, nullableInt(s.ProjectID), s.WebServer,
		s.PHPVersion, boolInt(s.SSLEnabled), aliases, s.ExtraDirectives)
	if err != nil {
		return fmt.Errorf("save site %s: %w", s.Domain, err)
	}
	if id, err := res.LastInsertId(); err == nil && id > 0 {
		s.ID = id
	}
	return nil
}

func nullableInt(v int64) any {
	if v <= 0 {
		return nil
	}
	return v
}

const siteSelectCols = `id, name, domain, document_root, COALESCE(project_id, 0), web_server, COALESCE(php_version, ''), ssl_enabled, COALESCE(aliases, ''), COALESCE(extra_directives, '')`

func scanSite(scanner interface{ Scan(dest ...any) error }) (*Site, error) {
	var s Site
	var sslInt int
	var aliases string
	if err := scanner.Scan(&s.ID, &s.Name, &s.Domain, &s.DocumentRoot, &s.ProjectID, &s.WebServer, &s.PHPVersion, &sslInt, &aliases, &s.ExtraDirectives); err != nil {
		return nil, err
	}
	s.SSLEnabled = sslInt != 0
	if aliases != "" {
		s.Aliases = strings.Split(aliases, ",")
	}
	return &s, nil
}

// GetByProject returns the site linked to projectID, or nil if none exists.
func (m *Manager) GetByProject(projectID int64) (*Site, error) {
	if m.db == nil || projectID <= 0 {
		return nil, nil
	}
	row := m.db.DB().QueryRow(`SELECT `+siteSelectCols+` FROM sites WHERE project_id = ?`, projectID)
	s, err := scanSite(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return s, nil
}

// GetByID returns a site by primary key, or nil if not found.
func (m *Manager) GetByID(id int64) (*Site, error) {
	if m.db == nil || id <= 0 {
		return nil, nil
	}
	row := m.db.DB().QueryRow(`SELECT `+siteSelectCols+` FROM sites WHERE id = ?`, id)
	s, err := scanSite(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return s, nil
}

// GetByDomain returns a site by domain name, or nil if not found.
func (m *Manager) GetByDomain(domain string) (*Site, error) {
	if m.db == nil {
		return nil, nil
	}
	domain = strings.TrimSpace(strings.ToLower(domain))
	row := m.db.DB().QueryRow(`SELECT `+siteSelectCols+` FROM sites WHERE domain = ?`, domain)
	s, err := scanSite(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return s, nil
}

// List returns all configured sites.
func (m *Manager) List() ([]*Site, error) {
	if m.db == nil {
		return nil, nil
	}
	rows, err := m.db.DB().Query(`SELECT ` + siteSelectCols + ` FROM sites ORDER BY domain ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Site
	for rows.Next() {
		s, err := scanSite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Remove deletes a site's vhost file and database record.
func (m *Manager) Remove(domain string) error {
	domain = strings.TrimSpace(strings.ToLower(domain))
	if domain == "" {
		return fmt.Errorf("domain is required")
	}

	for _, p := range []string{
		m.VhostPath("apache", domain),
		m.VhostPath("nginx", domain),
	} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove vhost %s: %w", p, err)
		}
	}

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

// RemoveByProject deletes the site linked to projectID, if any.
func (m *Manager) RemoveByProject(projectID int64) error {
	s, err := m.GetByProject(projectID)
	if err != nil || s == nil {
		return err
	}
	return m.Remove(s.Domain)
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
    <IfModule mod_proxy_fcgi.c>
        ProxyFCGISetEnvIf "reqenv('SCRIPT_FILENAME') =~ m#^(?:proxy:fcgi://[^/]+)?/?([A-Za-z]:/.*)$#" SCRIPT_FILENAME "$1"
    </IfModule>
    <FilesMatch "\.php$">
        SetHandler "proxy:fcgi://127.0.0.1:{{.FCGIPort}}/"
    </FilesMatch>
{{- if .ExtraDirectives}}
{{.ExtraDirectives}}
{{- end}}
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
    <IfModule mod_proxy_fcgi.c>
        ProxyFCGISetEnvIf "reqenv('SCRIPT_FILENAME') =~ m#^(?:proxy:fcgi://[^/]+)?/?([A-Za-z]:/.*)$#" SCRIPT_FILENAME "$1"
    </IfModule>
    <FilesMatch "\.php$">
        SetHandler "proxy:fcgi://127.0.0.1:{{.FCGIPort}}/"
    </FilesMatch>
{{- if .ExtraDirectives}}
{{.ExtraDirectives}}
{{- end}}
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
{{- if .ExtraDirectives}}
{{.ExtraDirectives}}
{{- end}}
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
{{- if .ExtraDirectives}}
{{.ExtraDirectives}}
{{- end}}
}
{{- end}}
`

func indentBlock(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = "    " + strings.TrimRight(l, " \t")
	}
	return strings.Join(lines, "\n")
}

func (m *Manager) renderVhost(s *Site, pair *ssl.CertPair, httpPort, httpsPort, fcgiPort int) error {
	var certPath, keyPath string
	if pair != nil {
		certPath = filepath.ToSlash(pair.CertPath)
		keyPath = filepath.ToSlash(pair.KeyPath)
	}
	sslOn := s.SSLEnabled && certPath != "" && keyPath != ""
	extra := indentBlock(s.ExtraDirectives)

	if s.WebServer == "nginx" {
		if err := m.ensureNginxFastCGIParams(); err != nil {
			return err
		}
		names := append([]string{s.Domain}, s.Aliases...)
		fcgiParams := filepath.ToSlash(filepath.Join(m.paths.NginxConfig(), "fastcgi_params"))
		data, err := config.RenderTemplate("nginx-vhost", nginxVhostTmpl, struct {
			HTTPPort        int
			HTTPSPort       int
			FCGIPort        int
			ServerNames     string
			DocRoot         string
			SSLEnabled      bool
			CertPath        string
			KeyPath         string
			FastCGIParams   string
			ExtraDirectives string
		}{
			HTTPPort:        httpPort,
			HTTPSPort:       httpsPort,
			FCGIPort:        fcgiPort,
			ServerNames:     strings.Join(names, " "),
			DocRoot:         filepath.ToSlash(s.DocumentRoot),
			SSLEnabled:      sslOn,
			CertPath:        certPath,
			KeyPath:         keyPath,
			FastCGIParams:   fcgiParams,
			ExtraDirectives: extra,
		})
		if err != nil {
			return err
		}
		return m.cfg.Save(m.VhostPath("nginx", s.Domain), data)
	}

	data, err := config.RenderTemplate("apache-vhost", apacheVhostTmpl, struct {
		HTTPPort        int
		HTTPSPort       int
		FCGIPort        int
		Domain          string
		ServerAlias     string
		DocRoot         string
		SSLEnabled      bool
		CertPath        string
		KeyPath         string
		ExtraDirectives string
	}{
		HTTPPort:        httpPort,
		HTTPSPort:       httpsPort,
		FCGIPort:        fcgiPort,
		Domain:          s.Domain,
		ServerAlias:     strings.Join(s.Aliases, " "),
		DocRoot:         filepath.ToSlash(s.DocumentRoot),
		SSLEnabled:      sslOn,
		CertPath:        certPath,
		KeyPath:         keyPath,
		ExtraDirectives: extra,
	})
	if err != nil {
		return err
	}
	return m.cfg.Save(m.VhostPath("apache", s.Domain), data)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

const defaultFastCGIParams = `fastcgi_param QUERY_STRING $query_string;
fastcgi_param REQUEST_METHOD $request_method;
fastcgi_param CONTENT_TYPE $content_type;
fastcgi_param CONTENT_LENGTH $content_length;
fastcgi_param SCRIPT_NAME $fastcgi_script_name;
fastcgi_param REQUEST_URI $request_uri;
fastcgi_param DOCUMENT_URI $document_uri;
fastcgi_param DOCUMENT_ROOT $document_root;
fastcgi_param SERVER_PROTOCOL $server_protocol;
fastcgi_param GATEWAY_INTERFACE CGI/1.1;
fastcgi_param SERVER_SOFTWARE nginx;
fastcgi_param REMOTE_ADDR $remote_addr;
fastcgi_param REMOTE_PORT $remote_port;
fastcgi_param SERVER_ADDR $server_addr;
fastcgi_param SERVER_PORT $server_port;
fastcgi_param SERVER_NAME $server_name;
`

func (m *Manager) ensureNginxFastCGIParams() error {
	nginxDir := m.paths.NginxConfig()
	if err := os.MkdirAll(nginxDir, 0o755); err != nil {
		return fmt.Errorf("create nginx config dir %s: %w", nginxDir, err)
	}
	dst := filepath.Join(nginxDir, "fastcgi_params")
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	if err := os.WriteFile(dst, []byte(defaultFastCGIParams), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	return nil
}
