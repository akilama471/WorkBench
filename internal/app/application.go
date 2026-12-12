package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/akilama471/WorkBench/internal/config"
	"github.com/akilama471/WorkBench/internal/core"
	"github.com/akilama471/WorkBench/internal/database"
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/network"
	pkg "github.com/akilama471/WorkBench/internal/package"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/internal/project"
	"github.com/akilama471/WorkBench/internal/runtime/node"
	"github.com/akilama471/WorkBench/internal/runtime/php"
	"github.com/akilama471/WorkBench/internal/runtime/python"
	"github.com/akilama471/WorkBench/internal/service"
	"github.com/akilama471/WorkBench/internal/service/apache"
	"github.com/akilama471/WorkBench/internal/service/mailpit"
	"github.com/akilama471/WorkBench/internal/service/mariadb"
	"github.com/akilama471/WorkBench/internal/service/mysql"
	"github.com/akilama471/WorkBench/internal/service/nginx"
	"github.com/akilama471/WorkBench/internal/service/phpcgi"
	"github.com/akilama471/WorkBench/internal/site"
	"github.com/akilama471/WorkBench/internal/ssl"
	"github.com/akilama471/WorkBench/internal/tool/phpmyadmin"
	"github.com/akilama471/WorkBench/pkg/events"
)

type Application struct {
	log     *logger.Logger
	paths   *filesystem.Paths
	events  *events.Bus
	db      *database.Database
	process process.Manager
	config  *config.Manager

	ServiceManager *core.ServiceManager
	Orchestrator   *core.Orchestrator
	RuntimeManager *core.RuntimeManager
	NodeRuntime    *node.Runtime
	PythonRuntime  *python.Runtime
	Environment    *core.EnvironmentManager
	ProjectManager *project.Manager
	PackageManager *pkg.Manager
	ConfigManager  *config.Manager
	ConfigWriter   *config.Writer
	ConfigLoader   *config.Loader
	SSLManager     *ssl.Manager
	SiteManager    *site.Manager
	PhpMyAdmin     *phpmyadmin.Tool
}

func New(rootDir string) (*Application, error) {
	log := logger.New(logger.LevelInfo, os.Stderr)

	paths := filesystem.NewPaths(rootDir)

	eventBus := events.NewBus()

	processMgr := process.NewManager()

	configMgr := config.NewManager()
	configWriter := config.NewWriter(configMgr)
	configLoader := config.NewLoader(configMgr)

	envManager := core.NewEnvironmentManager(paths, log)

	serviceManager := core.NewServiceManager()

	busOpt := service.WithEventBus(eventBus)
	apacheSvc := apache.NewService(paths, processMgr, log, busOpt)
	nginxSvc := nginx.NewService(paths, processMgr, log, busOpt)
	mariadbSvc := mariadb.NewService(paths, processMgr, log, busOpt)
	mysqlSvc := mysql.NewService(paths, processMgr, log, busOpt)
	mailpitSvc := mailpit.NewService(paths, processMgr, log, busOpt)
	phpcgiSvc := phpcgi.NewService(paths, processMgr, log, busOpt)

	for _, svc := range []service.Service{apacheSvc, nginxSvc, mariadbSvc, mysqlSvc, mailpitSvc, phpcgiSvc} {
		if err := serviceManager.Register(svc); err != nil {
			log.Warn(logger.CategoryApplication, "failed to register service", "id", svc.ID(), "error", err)
		}
	}

	orchestrator := core.NewOrchestrator(serviceManager.Manager(), log)
	runtimeManager := core.NewRuntimeManager(paths, log)
	nodeRT := node.NewRuntime(paths, log)
	pythonRT := python.NewRuntime(paths, log)
	sslMgr := ssl.NewManager(paths)
	siteMgr := site.NewManager(paths, nil, sslMgr)
	pmaTool := phpmyadmin.NewTool(paths, siteMgr)

	projectManager := project.NewManager()
	packageManager := pkg.NewManager(paths, log)

	app := &Application{
		log:            log,
		paths:          paths,
		events:         eventBus,
		process:        processMgr,
		config:         configMgr,
		ServiceManager: serviceManager,
		Orchestrator:   orchestrator,
		RuntimeManager: runtimeManager,
		NodeRuntime:    nodeRT,
		PythonRuntime:  pythonRT,
		Environment:    envManager,
		ProjectManager: projectManager,
		PackageManager: packageManager,
		ConfigManager:  configMgr,
		ConfigWriter:   configWriter,
		ConfigLoader:   configLoader,
		SSLManager:     sslMgr,
		SiteManager:    siteMgr,
		PhpMyAdmin:     pmaTool,
	}

	return app, nil
}

func (a *Application) InitializeEnvironment() error {
	a.log.Info(logger.CategoryApplication, "initializing environment", "root", a.paths.Root())
	return a.Environment.Initialize()
}

func (a *Application) OpenDatabase() error {
	dbPath := a.paths.Database()
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create database directory: %w", err)
	}

	db, err := database.Open(dbPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Initialize(); err != nil {
		db.Close()
		return fmt.Errorf("failed to initialize database: %w", err)
	}

	a.db = db
	a.SiteManager = site.NewManager(a.paths, db, a.SSLManager)
	a.PhpMyAdmin = phpmyadmin.NewTool(a.paths, a.SiteManager)
	a.log.Info(logger.CategoryDatabase, "database opened", "path", dbPath)
	return nil
}

func (a *Application) Database() *database.Database {
	return a.db
}

func (a *Application) Paths() *filesystem.Paths {
	return a.paths
}

func (a *Application) Logger() *logger.Logger {
	return a.log
}

func (a *Application) Startup() error {
	if err := a.InitializeEnvironment(); err != nil {
		return fmt.Errorf("failed to initialize environment: %w", err)
	}

	if err := a.OpenDatabase(); err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	a.log.Info(logger.CategoryApplication, "application started")
	return nil
}

func (a *Application) Close() error {
	if a.db != nil {
		return a.db.Close()
	}
	return nil
}

func (a *Application) StartService(id string) error {
	a.log.Info(logger.CategoryService, "starting service", "id", id)

	if id == "apache" || id == "nginx" {
		if phpVersion, err := a.CurrentPHPVersion(); err == nil && phpVersion != "" && phpVersion != "none" {
			phpPath := filepath.Dir(a.RuntimeManager.PHP().PHPBinaryPath(phpVersion))
			if id == "apache" {
				if apacheSvc, err := a.ServiceManager.GetService("apache"); err == nil {
					if configurable, ok := apacheSvc.(interface{ ConfigurePHP(string) error }); ok {
						if confErr := configurable.ConfigurePHP(phpPath); confErr != nil {
							a.log.Warn(logger.CategoryService, "failed to auto-configure Apache for PHP before starting", "error", confErr)
						}
					}
				}
			}
		}
	}

	err := a.Orchestrator.Start(id)
	if err == nil {
		a.events.Publish(events.Event{Type: events.ServiceStarted, Payload: id})
	} else {
		a.events.Publish(events.Event{Type: events.ServiceError, Payload: map[string]string{"service": id, "error": err.Error()}})
	}
	return err
}

func (a *Application) StopService(id string) error {
	a.log.Info(logger.CategoryService, "stopping service", "id", id)
	err := a.Orchestrator.Stop(id)
	if err == nil {
		a.events.Publish(events.Event{Type: events.ServiceStopped, Payload: id})
	} else {
		a.events.Publish(events.Event{Type: events.ServiceError, Payload: map[string]string{"service": id, "error": err.Error()}})
	}
	return err
}

func (a *Application) RestartService(id string) error {
	a.log.Info(logger.CategoryService, "restarting service", "id", id)
	err := a.Orchestrator.Restart(id)
	if err == nil {
		a.events.Publish(events.Event{Type: events.ServiceStatusChanged, Payload: id})
	}
	return err
}

func (a *Application) ServiceStatus(id string) (string, error) {
	status, err := a.ServiceManager.Status(id)
	if err != nil {
		return "", err
	}
	return status.String(), nil
}

func (a *Application) ListPHPVersions() ([]string, error) {
	versions, err := a.RuntimeManager.ListPHPVersions()
	if err != nil {
		return nil, err
	}

	var result []string
	for _, v := range versions {
		result = append(result, v.Version)
	}
	return result, nil
}

func (a *Application) CurrentPHPVersion() (string, error) {
	return a.RuntimeManager.CurrentPHPVersion()
}

func (a *Application) SwitchPHPVersion(version string) error {
	a.log.Info(logger.CategoryRuntime, "switching PHP version", "target", version)

	err := a.RuntimeManager.SwitchPHPVersion(version)
	if err != nil {
		a.events.Publish(events.Event{Type: events.ServiceError, Payload: map[string]string{"component": "php", "error": err.Error()}})
		return err
	}

	phpPath := filepath.Dir(a.RuntimeManager.PHP().PHPBinaryPath(version))
	if iniErr := php.EnsureINI(phpPath, php.INIOptions{
		ErrorLog: filepath.Join(a.Paths().PHPLogs(), "php_errors.log"),
		SMTPHost: "127.0.0.1",
		SMTPPort: 1025,
	}); iniErr != nil {
		a.log.Warn(logger.CategoryRuntime, "Failed to update php.ini for PHP", "error", iniErr)
	}

	if apacheSvc, err := a.ServiceManager.GetService("apache"); err == nil {
		if configurable, ok := apacheSvc.(interface{ ConfigurePHP(string) error }); ok {
			if confErr := configurable.ConfigurePHP(phpPath); confErr != nil {
				a.log.Warn(logger.CategoryRuntime, "Failed to configure Apache for PHP", "error", confErr)
				return fmt.Errorf("failed to configure Apache for PHP: %w", confErr)
			}
		}
	}

	a.events.Publish(events.Event{Type: events.PHPVersionChanged, Payload: version})

	if a.isServiceRunning("php-cgi") {
		a.log.Info(logger.CategoryRuntime, "restarting PHP FastCGI for PHP change", "php", version)
		if restartErr := a.RestartService("php-cgi"); restartErr != nil {
			a.log.Warn(logger.CategoryRuntime, "php-cgi restart after PHP switch failed", "error", restartErr)
		}
	}

	if a.isServiceRunning("apache") {
		a.log.Info(logger.CategoryRuntime, "restarting Apache for PHP change", "php", version)
		if restartErr := a.RestartService("apache"); restartErr != nil {
			a.log.Warn(logger.CategoryRuntime, "Apache restart after PHP switch failed", "error", restartErr)
		}
	}

	return nil
}

func (a *Application) ListServiceVersions(serviceID string) ([]string, error) {
	if serviceID == "php" {
		return a.ListPHPVersions()
	}
	binDir := filepath.Join(a.Paths().Bin(), serviceID)
	entries, err := os.ReadDir(binDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var versions []string
	for _, e := range entries {
		if e.IsDir() {
			versions = append(versions, e.Name())
		}
	}
	return versions, nil
}

func (a *Application) CurrentServiceVersion(serviceID string) (string, error) {
	if serviceID == "php" {
		return a.CurrentPHPVersion()
	}
	activeFile := filepath.Join(a.Paths().Active(), serviceID)
	data, err := os.ReadFile(activeFile)
	if err == nil {
		activeVersion := strings.TrimSpace(string(data))
		// Strip BOM if present
		activeVersion = strings.TrimPrefix(activeVersion, "\xef\xbb\xbf")
		activeVersion = strings.TrimPrefix(activeVersion, "\xff\xfe")
		activeVersion = strings.TrimPrefix(activeVersion, "\xfe\xff")
		// Remove null bytes
		activeVersion = strings.ReplaceAll(activeVersion, "\x00", "")
		activeVersion = strings.TrimSpace(activeVersion)
		// Verify it actually exists
		if info, err := os.Stat(filepath.Join(a.Paths().Bin(), serviceID, activeVersion)); err == nil && info.IsDir() {
			return activeVersion, nil
		}
	}
	// Fallback to the first available directory
	versions, _ := a.ListServiceVersions(serviceID)
	if len(versions) > 0 {
		return versions[0], nil
	}
	return "none", nil
}

func (a *Application) SwitchServiceVersion(serviceID, version string) error {
	if serviceID == "php" {
		return a.SwitchPHPVersion(version)
	}

	// Verify version exists
	versions, err := a.ListServiceVersions(serviceID)
	if err != nil {
		return err
	}
	found := false
	for _, v := range versions {
		if v == version {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("version %s not installed for %s", version, serviceID)
	}

	activeFile := filepath.Join(a.Paths().Active(), serviceID)
	os.MkdirAll(filepath.Dir(activeFile), 0755)

	if err := os.WriteFile(activeFile, []byte(version), 0644); err != nil {
		return err
	}

	if a.isServiceRunning(serviceID) {
		a.log.Info(logger.CategoryRuntime, "restarting service for version change", "service", serviceID, "version", version)
		if restartErr := a.RestartService(serviceID); restartErr != nil {
			a.log.Warn(logger.CategoryRuntime, "service restart after version switch failed", "service", serviceID, "error", restartErr)
		}
	}

	return nil
}

func (a *Application) isServiceRunning(id string) bool {
	status, err := a.ServiceManager.Status(id)
	if err != nil {
		return false
	}
	return status.String() == "Running"
}

func (a *Application) GetEnvironmentStatus() map[string]string {
	summary := make(map[string]string)

	for _, svc := range a.ServiceManager.AllServices() {
		summary[svc.ID()] = svc.Status().String()
	}

	phpVersion, err := a.CurrentPHPVersion()
	if err != nil || phpVersion == "" || phpVersion == "none" {
		summary["php"] = "none"
	} else {
		summary["php"] = phpVersion
	}

	return summary
}

func (a *Application) InstallPackage(serviceType, zipPath string) (string, error) {
	a.log.Info(logger.CategoryPackage, "installing local zip package", "service", serviceType, "zipPath", zipPath)
	version, err := a.PackageManager.InstallLocalZip(serviceType, zipPath)
	if err != nil {
		return "", err
	}

	if strings.ToLower(serviceType) == "php" {
		current, _ := a.CurrentPHPVersion()
		if current == "" || current == "none" {
			a.log.Info(logger.CategoryRuntime, "auto-setting newly installed PHP as active", "version", version)
			_ = a.SwitchPHPVersion(version)
		}
	}

	return version, nil
}

func (a *Application) Events() *events.Bus {
	return a.events
}

func (a *Application) ScanProjects() ([]*project.Project, error) {
	wwwPath := a.paths.WWW()
	scanned, err := a.ProjectManager.ScanDirectory(wwwPath)
	if err != nil {
		return nil, fmt.Errorf("failed to scan projects directory: %w", err)
	}

	if a.db != nil {
		for _, p := range scanned {
			if err := a.db.SaveProject(p.Name, p.Path, p.Type); err != nil {
				a.log.Warn(logger.CategoryDatabase, "failed to save project to DB", "path", p.Path, "error", err)
			}
		}
	}

	return a.ListProjects()
}

func (a *Application) ListProjects() ([]*project.Project, error) {
	if a.db != nil {
		records, err := a.db.GetAllProjects()
		if err == nil {
			for _, rec := range records {
				// Reconcile with filesystem reality (ADR-013)
				if _, err := os.Stat(rec.Path); os.IsNotExist(err) {
					_ = a.db.DeleteProjectByPath(rec.Path)
					a.ProjectManager.Remove(rec.Path)
					continue
				}

				if _, exists := a.ProjectManager.Get(rec.Path); !exists {
					_, _ = a.ProjectManager.Add(rec.Path)
				}
			}
		}
	}

	return a.ProjectManager.List(), nil
}

func (a *Application) AddProject(path string) (*project.Project, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("invalid path %s: %w", path, err)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("project path does not exist %s: %w", absPath, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("project path is not a directory %s", absPath)
	}

	p, err := a.ProjectManager.Add(absPath)
	if err != nil {
		return nil, err
	}

	if a.db != nil {
		if err := a.db.SaveProject(p.Name, p.Path, p.Type); err != nil {
			a.log.Warn(logger.CategoryDatabase, "failed to persist project to DB", "path", p.Path, "error", err)
		}
	}

	return p, nil
}

func (a *Application) RemoveProject(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}

	a.ProjectManager.Remove(absPath)

	if a.db != nil {
		if err := a.db.DeleteProjectByPath(absPath); err != nil {
			return fmt.Errorf("failed to delete project from DB: %w", err)
		}
	}

	return nil
}

// AddSite registers a virtual host and renders its Apache/Nginx config.
func (a *Application) AddSite(s *site.Site) error {
	if a.SiteManager == nil {
		return fmt.Errorf("site manager not initialized")
	}
	return a.SiteManager.Add(s)
}

// ListSites returns all configured virtual hosts.
func (a *Application) ListSites() ([]*site.Site, error) {
	if a.SiteManager == nil {
		return nil, nil
	}
	return a.SiteManager.List()
}

// RemoveSite deletes a virtual host by domain.
func (a *Application) RemoveSite(domain string) error {
	if a.SiteManager == nil {
		return fmt.Errorf("site manager not initialized")
	}
	return a.SiteManager.Remove(domain)
}

// SyncHosts writes all managed virtual host domains into the OS hosts file.
// Requires Administrator / root privileges.
func (a *Application) SyncHosts() error {
	domains, err := a.ListSites()
	if err != nil {
		return err
	}
	var list []string
	for _, s := range domains {
		list = append(list, s.Domain)
		list = append(list, s.Aliases...)
	}
	return site.SyncHosts(site.SystemHostsPath(), list)
}

// TrustSSLCA installs the WorkBench local Root CA into the OS trust store.
func (a *Application) TrustSSLCA() error {
	return a.SSLManager.TrustCA()
}

// UntrustSSLCA removes the WorkBench local Root CA from the OS trust store.
func (a *Application) UntrustSSLCA() error {
	return a.SSLManager.UntrustCA()
}

// CheckPort reports whether port is free and, if busy, returns its owner info.
func (a *Application) CheckPort(port int) (bool, network.OwnerInfo, bool) {
	if network.IsFree(port) {
		return true, network.OwnerInfo{}, false
	}
	owner, ok := network.Owner(port)
	return false, owner, ok
}

// ListNodeVersions returns installed Node.js versions.
func (a *Application) ListNodeVersions() ([]string, error) {
	vers, err := a.NodeRuntime.InstalledVersions()
	if err != nil {
		return nil, err
	}
	out := make([]string, len(vers))
	for i, v := range vers {
		out[i] = v.Version
	}
	return out, nil
}

// SwitchNodeVersion activates a Node.js version.
func (a *Application) SwitchNodeVersion(version string) error {
	return a.NodeRuntime.Use(version)
}

// ListPythonVersions returns installed Python versions.
func (a *Application) ListPythonVersions() ([]string, error) {
	vers, err := a.PythonRuntime.InstalledVersions()
	if err != nil {
		return nil, err
	}
	out := make([]string, len(vers))
	for i, v := range vers {
		out[i] = v.Version
	}
	return out, nil
}

// SwitchPythonVersion activates a Python version.
func (a *Application) SwitchPythonVersion(version string) error {
	return a.PythonRuntime.Use(version)
}

// ConfigurePhpMyAdmin generates phpMyAdmin config, registers phpmyadmin.test,
// and writes a localhost/phpmyadmin alias for the selected web server.
func (a *Application) ConfigurePhpMyAdmin(dbPort int, webServer string, sslEnabled bool) error {
	if err := a.PhpMyAdmin.Configure(dbPort, webServer, sslEnabled); err != nil {
		return err
	}

	// Apply the new vhost/alias to the selected web server.
	switch strings.ToLower(strings.TrimSpace(webServer)) {
	case "nginx":
		if a.isServiceRunning("nginx") {
			if svc, err := a.ServiceManager.GetService("nginx"); err == nil {
				if r, ok := svc.(interface{ Reload() error }); ok {
					if err := r.Reload(); err != nil {
						a.log.Warn(logger.CategoryService, "nginx reload after phpMyAdmin configure failed", "error", err)
					}
				}
			}
		}
	default:
		if a.isServiceRunning("apache") {
			if svc, err := a.ServiceManager.GetService("apache"); err == nil {
				if r, ok := svc.(interface{ Reload() error }); ok {
					if err := r.Reload(); err != nil {
						a.log.Warn(logger.CategoryService, "apache reload after phpMyAdmin configure failed", "error", err)
					}
				}
			}
		}
	}

	// Ensure the local domain resolves. Hosts file needs admin/root on Windows.
	if err := a.SyncHosts(); err != nil {
		return fmt.Errorf("phpMyAdmin configured, but hosts file was not updated (run as Administrator/root to enable phpmyadmin.test): %w", err)
	}
	return nil
}
