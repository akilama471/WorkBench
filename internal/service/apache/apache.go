package apache

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/akilama471/WorkBench/internal/config"
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/internal/service"
	"github.com/akilama471/WorkBench/internal/service/common"
)

const (
	defaultHTTPPort  = 80
	defaultHTTPSPort = 443
	defaultFCGIPort  = 9000
)

// Service supervises Apache HTTP Server using the shared service.Supervisor.
type Service struct {
	*service.Supervisor
	env *service.Env
	def *Definition
}

// NewService creates a supervised Apache service.
func NewService(paths *filesystem.Paths, proc process.Manager, log *logger.Logger, opts ...service.SupervisorOption) *Service {
	env := &service.Env{
		Paths:   paths,
		Process: proc,
		Log:     log,
	}
	def := &Definition{}
	return &Service{
		Supervisor: service.NewSupervisor(def, env, opts...),
		env:        env,
		def:        def,
	}
}

// IsInstalled reports whether an Apache binary directory exists.
func (s *Service) IsInstalled() bool {
	binDir, _ := s.def.resolveBinDir(s.env)
	info, err := os.Stat(binDir)
	return err == nil && info.IsDir()
}

// SetPorts configures HTTP and HTTPS ports for Apache.
func (s *Service) SetPorts(httpPort, httpsPort int) {
	if s.env.Ports == nil {
		s.env.Ports = make(map[string]int)
	}
	if httpPort > 0 {
		s.env.Ports["http"] = httpPort
	}
	if httpsPort > 0 {
		s.env.Ports["https"] = httpsPort
	}
}

// ErrorLogPath returns Apache's error log path.
func (s *Service) ErrorLogPath() string {
	return filepath.Join(s.env.Paths.ApacheLogs(), "error.log")
}

// AccessLogPath returns Apache's access log path.
func (s *Service) AccessLogPath() string {
	return filepath.Join(s.env.Paths.ApacheLogs(), "access.log")
}

// ConfigurePHP configures Apache to handle .php requests via PHP FastCGI.
func (s *Service) ConfigurePHP(phpVersionPath string) error {
	inst, _ := s.def.Resolve(s.env)
	if err := s.def.ensureConfig(s.env, inst); err != nil {
		return fmt.Errorf("failed to prepare Apache config: %w", err)
	}

	conf := s.def.resolveConfig(s.env)
	if conf == "" {
		return fmt.Errorf("Apache configuration file not found")
	}

	if err := s.def.enableFastCGI(s.env, conf, s.env.Port("fcgi", defaultFCGIPort)); err != nil {
		return fmt.Errorf("failed to configure Apache PHP FastCGI: %w", err)
	}

	if s.env.Log != nil {
		s.env.Log.Info(logger.CategoryService, "Apache PHP FastCGI configured", "php_path", phpVersionPath)
	}
	return nil
}

// Definition declares Apache's lifecycle for service.Supervisor.
type Definition struct{}

func (d *Definition) ID() string   { return "apache" }
func (d *Definition) Name() string { return "Apache" }
func (d *Definition) Kind() service.Kind {
	return service.KindWebServer
}

func (d *Definition) Ports(env *service.Env) []service.PortSpec {
	ports := []service.PortSpec{
		{Name: "http", Port: env.Port("http", defaultHTTPPort)},
	}
	if p := env.Port("https", 0); p > 0 {
		ports = append(ports, service.PortSpec{Name: "https", Port: p, SSL: true})
	}
	return ports
}

func (d *Definition) Dependencies() []string { return []string{"php-cgi"} }
func (d *Definition) Conflicts() []string    { return nil }

func (d *Definition) resolveBinDir(env *service.Env) (string, string) {
	return common.ResolveActiveOrLatestBinDir(
		filepath.Join(env.Paths.Bin(), "apache"),
		filepath.Join(env.Paths.Active(), "apache"),
		filepath.Join("bin", "httpd.exe"),
		filepath.Join("bin", "httpd"),
		"httpd.exe",
		"httpd",
	)
}

func (d *Definition) Resolve(env *service.Env) (*service.Installation, error) {
	binDir, ver := d.resolveBinDir(env)
	if info, err := os.Stat(binDir); err != nil || !info.IsDir() {
		return nil, service.ErrServiceNotInstalled
	}
	exe := common.ResolveExecutable(binDir,
		filepath.Join("bin", "httpd.exe"),
		"httpd.exe",
		filepath.Join("bin", "httpd"),
		"httpd",
	)
	if exe == "" {
		return nil, fmt.Errorf("Apache httpd executable not found in %s", binDir)
	}
	return &service.Installation{
		BinDir:     binDir,
		Executable: exe,
		ConfigPath: d.resolveConfig(env),
		Version:    ver,
	}, nil
}

func (d *Definition) resolveConfig(env *service.Env) string {
	conf := filepath.Join(env.Paths.ApacheConfig(), "httpd.conf")
	if _, err := os.Stat(conf); err == nil {
		return conf
	}
	return ""
}

func (d *Definition) resolveDistributionConfig(env *service.Env) string {
	binDir, _ := d.resolveBinDir(env)
	conf := filepath.Join(binDir, "conf", "httpd.conf")
	if _, err := os.Stat(conf); err == nil {
		return conf
	}
	return ""
}

func (d *Definition) Prepare(env *service.Env, inst *service.Installation) error {
	if err := os.MkdirAll(env.Paths.ApacheLogs(), 0o755); err != nil {
		return err
	}
	if err := d.ensureConfig(env, inst); err != nil {
		return err
	}
	if inst != nil && inst.ConfigPath == "" {
		inst.ConfigPath = d.resolveConfig(env)
	}
	return nil
}

func (d *Definition) Validate(env *service.Env, inst *service.Installation) error {
	if inst == nil || inst.Executable == "" || inst.ConfigPath == "" {
		return nil
	}
	out, err := env.Process.Run(process.StartConfig{
		Executable: inst.Executable,
		Args:       []string{"-t", "-f", inst.ConfigPath},
		Directory:  inst.BinDir,
		Timeout:    10 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("httpd -t failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (d *Definition) Command(env *service.Env, inst *service.Installation) process.StartConfig {
	var args []string
	if inst.ConfigPath != "" {
		args = []string{"-f", inst.ConfigPath}
	}
	return process.StartConfig{
		Executable: inst.Executable,
		Args:       args,
		Directory:  inst.BinDir,
	}
}

func (d *Definition) Shutdown(env *service.Env, inst *service.Installation, pid int) error {
	if inst == nil || inst.Executable == "" {
		return fmt.Errorf("no installation")
	}
	var args []string
	if inst.ConfigPath != "" {
		args = []string{"-k", "shutdown", "-f", inst.ConfigPath}
	} else {
		args = []string{"-k", "shutdown"}
	}
	_, err := env.Process.Run(process.StartConfig{
		Executable: inst.Executable,
		Args:       args,
		Directory:  inst.BinDir,
		Timeout:    10 * time.Second,
	})
	return err
}

func (d *Definition) Reload(env *service.Env, inst *service.Installation) error {
	if inst == nil || inst.Executable == "" {
		return fmt.Errorf("no installation")
	}
	var args []string
	if inst.ConfigPath != "" {
		args = []string{"-k", "graceful", "-f", inst.ConfigPath}
	} else {
		args = []string{"-k", "graceful"}
	}
	out, err := env.Process.Run(process.StartConfig{
		Executable: inst.Executable,
		Args:       args,
		Directory:  inst.BinDir,
		Timeout:    10 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("httpd graceful reload failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (d *Definition) Probe(env *service.Env, inst *service.Installation) service.HealthProbe {
	return service.TCPProbe{Host: "127.0.0.1", Port: env.Port("http", defaultHTTPPort)}
}

func (d *Definition) PIDFile(env *service.Env, inst *service.Installation) string {
	binDir, _ := d.resolveBinDir(env)
	return filepath.Join(binDir, "logs", "httpd.pid")
}

func (d *Definition) Logs(env *service.Env) []service.LogSource {
	return []service.LogSource{
		{Name: "Error Log", Path: filepath.Join(env.Paths.ApacheLogs(), "error.log")},
		{Name: "Access Log", Path: filepath.Join(env.Paths.ApacheLogs(), "access.log")},
	}
}

func (d *Definition) ensureConfig(env *service.Env, inst *service.Installation) error {
	etcDir := env.Paths.ApacheConfig()
	sitesEnabledDir := filepath.Join(etcDir, "sites-enabled")
	confDDir := filepath.Join(etcDir, "conf.d")
	if err := os.MkdirAll(sitesEnabledDir, 0o755); err != nil {
		return fmt.Errorf("failed to create sites-enabled directory: %w", err)
	}
	if err := os.MkdirAll(confDDir, 0o755); err != nil {
		return fmt.Errorf("failed to create conf.d directory: %w", err)
	}

	binDir, _ := d.resolveBinDir(env)
	wwwDir := env.Paths.WWW()
	logsDir := env.Paths.ApacheLogs()
	httpPort := env.Port("http", defaultHTTPPort)

	targetConf := filepath.Join(etcDir, "httpd.conf")
	existing := d.resolveConfig(env)

	var content string
	if existing == "" {
		distConf := d.resolveDistributionConfig(env)
		if distConf == "" {
			return fmt.Errorf("no httpd.conf found in distribution or etc/apache")
		}
		data, err := os.ReadFile(distConf)
		if err != nil {
			return fmt.Errorf("failed to read distribution httpd.conf: %w", err)
		}
		content = string(data)
		content = removeConfigLinesContaining(content, "etc/apache2/alias")
		content = removeConfigLinesContaining(content, "etc/apache2/sites-enabled")
		content = removeConfigLinesContaining(content, "etc/apache2/httpd-ssl.conf")
		content = removeConfigLinesContaining(content, "etc/apache2/mod_php.conf")
	} else {
		data, err := os.ReadFile(existing)
		if err != nil {
			return fmt.Errorf("failed to read httpd.conf: %w", err)
		}
		content = string(data)
	}

	updated := syncApacheConfigPaths(content, binDir, wwwDir, logsDir, sitesEnabledDir, confDDir, httpPort)
	if existing == "" || updated != content {
		if err := config.NewManager().Save(targetConf, []byte(updated)); err != nil {
			return fmt.Errorf("failed to write httpd.conf: %w", err)
		}
	}

	defaultSitePath := filepath.Join(sitesEnabledDir, "00-default.conf")
	defaultSite := fmt.Sprintf(`<VirtualHost *:%d>
    DocumentRoot "%s"
    ServerName localhost
    DirectoryIndex index.php index.html
    <Directory "%s">
        Options Indexes FollowSymLinks
        AllowOverride All
        Require all granted
    </Directory>
</VirtualHost>
`, httpPort, filepath.ToSlash(wwwDir), filepath.ToSlash(wwwDir))
	if curSite, err := os.ReadFile(defaultSitePath); err != nil || string(curSite) != defaultSite {
		if err := os.WriteFile(defaultSitePath, []byte(defaultSite), 0o644); err != nil {
			return fmt.Errorf("failed to write 00-default.conf: %w", err)
		}
	}
	return nil
}

func syncApacheConfigPaths(content, binDir, wwwDir, logsDir, sitesEnabledDir, confDDir string, httpPort int) string {
	slashBin := filepath.ToSlash(binDir)
	slashWWW := filepath.ToSlash(wwwDir)
	slashLogs := filepath.ToSlash(logsDir)

	content = replaceConfigValue(content, "Define SRVROOT", fmt.Sprintf(`Define SRVROOT "%s"`, slashBin))
	content = replaceConfigValue(content, "ServerRoot", fmt.Sprintf(`ServerRoot "%s"`, slashBin))
	content = replaceConfigLine(content, "Listen", fmt.Sprintf(`Listen %d`, httpPort))
	content = replaceConfigValue(content, "DocumentRoot", fmt.Sprintf(`DocumentRoot "%s"`, slashWWW))
	content = replaceDocumentRootDirectory(content, fmt.Sprintf(`<Directory "%s">`, slashWWW))
	content = replaceConfigLine(content, "ErrorLog", fmt.Sprintf(`ErrorLog "%s"`, filepath.ToSlash(filepath.Join(logsDir, "error.log"))))
	content = replaceConfigLine(content, "CustomLog", fmt.Sprintf(`CustomLog "%s" common`, filepath.ToSlash(filepath.Join(logsDir, "access.log"))))
	_ = slashLogs

	if !strings.Contains(content, "ServerName localhost") {
		content += "\nServerName localhost\n"
	}

	// Replace any stale IncludeOptional lines for sites-enabled / conf.d with current paths.
	content = removeConfigLinesContaining(content, "sites-enabled/*.conf")
	content = removeConfigLinesContaining(content, "conf.d/*.conf")

	includeSites := fmt.Sprintf(`IncludeOptional "%s/*.conf"`, filepath.ToSlash(sitesEnabledDir))
	includeConfD := fmt.Sprintf(`IncludeOptional "%s/*.conf"`, filepath.ToSlash(confDDir))
	content = strings.TrimRight(content, "\r\n") + "\n\n" + includeSites + "\n" + includeConfD + "\n"
	return content
}

func (d *Definition) enableFastCGI(env *service.Env, confPath string, fcgiPort int) error {
	confDDir := filepath.Join(env.Paths.ApacheConfig(), "conf.d")
	if err := os.MkdirAll(confDDir, 0o755); err != nil {
		return err
	}

	// Write conf.d/php-fcgi.conf using template.
	// Trailing slash after the port is required by Apache mod_proxy_fcgi on
	// Windows; without it Apache concatenates the drive letter (e.g. "9000e:").
	// ProxyFCGISetEnvIf ensures SCRIPT_FILENAME is the exact Windows path
	// (without a leading "/" or "proxy:fcgi://" prefix) so php-cgi finds it.
	fcgiTmpl := `# Managed by WorkBench (PHP FastCGI)
<IfModule mod_proxy_fcgi.c>
    ProxyFCGISetEnvIf "reqenv('SCRIPT_FILENAME') =~ m#^(?:proxy:fcgi://[^/]+)?/?([A-Za-z]:/.*)$#" SCRIPT_FILENAME "$1"
</IfModule>
<FilesMatch "\.php$">
    SetHandler "proxy:fcgi://127.0.0.1:{{.Port}}/"
</FilesMatch>
`
	rendered, err := config.RenderTemplate("apache-php-fcgi", fcgiTmpl, struct{ Port int }{Port: fcgiPort})
	if err != nil {
		return err
	}
	fcgiConfPath := filepath.Join(confDDir, "php-fcgi.conf")
	if err := config.NewManager().Replace(fcgiConfPath, rendered); err != nil {
		return err
	}

	// Ensure proxy_module and proxy_fcgi_module are enabled in httpd.conf and remove legacy mod_php.
	data, err := os.ReadFile(confPath)
	if err != nil {
		return err
	}
	content := string(data)
	content = uncommentModule(content, "proxy_module")
	content = uncommentModule(content, "proxy_fcgi_module")
	content = uncommentModule(content, "ssl_module")
	content = uncommentModule(content, "rewrite_module")
	content = removeConfigLinesContaining(content, "php_module")
	content = removeConfigLines(content, "PHPIniDir")

	includeConfD := fmt.Sprintf(`IncludeOptional "%s/*.conf"`, filepath.ToSlash(confDDir))
	if !strings.Contains(content, includeConfD) {
		content += "\n" + includeConfD + "\n"
	}

	return config.NewManager().ApplyAndValidate(confPath, []byte(content), func() error {
		inst, err := d.Resolve(env)
		if err != nil {
			return nil
		}
		return d.Validate(env, inst)
	})
}

func uncommentModule(content, moduleName string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			uncommented := strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			if strings.HasPrefix(uncommented, "LoadModule "+moduleName+" ") {
				lines[i] = uncommented
			}
		}
	}
	return strings.Join(lines, "\n")
}

func replaceConfigValue(content, directive, newValue string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), directive) {
			lines[i] = newValue
		}
	}
	return strings.Join(lines, "\n")
}

func replaceConfigLine(content, directive, newValue string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, directive+" ") || strings.HasPrefix(trimmed, directive+"\t") {
			lines[i] = newValue
		}
	}
	return strings.Join(lines, "\n")
}

func removeConfigLines(content, directive string) string {
	lines := strings.Split(content, "\n")
	var out []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, directive+" ") || strings.HasPrefix(trimmed, directive+"\t") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func removeConfigLinesContaining(content, search string) string {
	lines := strings.Split(content, "\n")
	var out []string
	for _, line := range lines {
		if strings.Contains(line, search) {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func replaceDocumentRootDirectory(content, newValue string) string {
	lines := strings.Split(content, "\n")
	afterDocRoot := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "DocumentRoot ") || strings.HasPrefix(trimmed, "DocumentRoot\t") {
			afterDocRoot = true
			continue
		}
		if strings.HasPrefix(trimmed, "<Directory") &&
			(afterDocRoot || strings.Contains(trimmed, "htdocs") || strings.Contains(trimmed, "${SRVROOT}")) {
			lines[i] = newValue
			afterDocRoot = false
		}
	}
	return strings.Join(lines, "\n")
}
