package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/platform"
	"github.com/akilama471/WorkBench/internal/project"
	"github.com/akilama471/WorkBench/internal/service"
	"github.com/akilama471/WorkBench/internal/service/phpcgi"
	"github.com/akilama471/WorkBench/internal/site"
)

const settingEditorCommand = "editor.command"

// ProjectDetails combines a tracked project with its optional virtual host site.
type ProjectDetails struct {
	Project *project.Project
	Site    *site.Site
}

// ProjectSiteSettings represents the editable per-project web server and domain configuration.
type ProjectSiteSettings struct {
	Enabled         bool
	Domain          string
	DocumentRoot    string
	WebServer       string // "apache" or "nginx"
	PHPVersion      string // "" means active/default PHP
	SSL             bool
	Aliases         []string
	ExtraDirectives string
}

func projectDomainOptOutKey(projectID int64) string {
	return fmt.Sprintf("project.%d.domain_opt_out", projectID)
}

func (a *Application) configureSiteManager() {
	if a.SiteManager == nil {
		return
	}
	a.SiteManager.SetPortResolver(func(webServer, phpVersion string) site.Ports {
		ports := site.Ports{HTTP: 80, HTTPS: 443, FCGI: a.fcgiPortForPHP(phpVersion)}
		if a.ServiceManager != nil {
			if svc, err := a.ServiceManager.GetService(webServer); err == nil {
				if p := svc.Port(); p > 0 {
					ports.HTTP = p
				}
			}
		}
		return ports
	})
}

func (a *Application) fcgiPortForPHP(version string) int {
	basePort := 9000
	if a.ServiceManager != nil {
		if svc, err := a.ServiceManager.GetService("php-cgi"); err == nil {
			if p := svc.Port(); p > 0 {
				basePort = p
			}
		}
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return basePort
	}
	if cur, err := a.CurrentPHPVersion(); err == nil && cur == version {
		return basePort
	}

	a.phpPoolMu.Lock()
	defer a.phpPoolMu.Unlock()
	if port, ok := a.versionedPHPPorts[version]; ok {
		return port
	}
	nextPort := basePort + 1
	used := map[int]bool{basePort: true}
	for _, p := range a.versionedPHPPorts {
		used[p] = true
	}
	for used[nextPort] {
		nextPort++
	}
	a.versionedPHPPorts[version] = nextPort
	return nextPort
}

func (a *Application) ensureProjectPHPPools() {
	if a.SiteManager == nil {
		return
	}
	sites, err := a.SiteManager.List()
	if err != nil {
		return
	}
	curPHP, _ := a.CurrentPHPVersion()
	for _, s := range sites {
		if s.PHPVersion == "" || s.PHPVersion == curPHP {
			continue
		}
		if err := a.ensureVersionedPHPPool(s.PHPVersion); err != nil {
			a.log.Warn(logger.CategoryService, "failed to start versioned PHP-CGI pool", "version", s.PHPVersion, "error", err)
		}
	}
}

func (a *Application) ensureVersionedPHPPool(version string) error {
	version = strings.TrimSpace(version)
	if version == "" {
		return nil
	}
	if cur, err := a.CurrentPHPVersion(); err == nil && cur == version {
		return nil
	}
	port := a.fcgiPortForPHP(version)

	a.phpPoolMu.Lock()
	svc, ok := a.versionedPHP[version]
	if !ok {
		svc = phpcgi.NewVersionedService(a.paths, a.process, a.log, version, port, service.WithEventBus(a.events))
		a.versionedPHP[version] = svc
	}
	a.phpPoolMu.Unlock()

	if svc.Status() == service.StatusRunning {
		return nil
	}
	return svc.Start()
}

func (a *Application) stopVersionedPHPPools() {
	a.phpPoolMu.Lock()
	pools := make([]*phpcgi.Service, 0, len(a.versionedPHP))
	for _, svc := range a.versionedPHP {
		pools = append(pools, svc)
	}
	a.phpPoolMu.Unlock()

	for _, svc := range pools {
		if svc.Status() == service.StatusRunning {
			if err := svc.Stop(); err != nil {
				a.log.Warn(logger.CategoryService, "failed to stop versioned PHP-CGI pool", "id", svc.ID(), "error", err)
			}
		}
	}
}

func (a *Application) defaultWebServer() string {
	if a.ServiceManager != nil {
		apacheSvc, errA := a.ServiceManager.GetService("apache")
		nginxSvc, errN := a.ServiceManager.GetService("nginx")
		if errA == nil && apacheSvc.IsInstalled() {
			return "apache"
		}
		if errN == nil && nginxSvc.IsInstalled() {
			return "nginx"
		}
	}
	return "apache"
}

func (a *Application) configTestWebServer(name string) error {
	if a.ServiceManager == nil {
		return nil
	}
	svc, err := a.ServiceManager.GetService(strings.ToLower(strings.TrimSpace(name)))
	if err != nil || !svc.IsInstalled() {
		return nil
	}
	if tester, ok := svc.(interface{ ConfigTest() error }); ok {
		return tester.ConfigTest()
	}
	return nil
}

func (a *Application) reloadWebServer(name string) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = "apache"
	}
	if !a.isServiceRunning(name) {
		return
	}
	svc, err := a.ServiceManager.GetService(name)
	if err != nil {
		return
	}
	if r, ok := svc.(interface{ Reload() error }); ok {
		if err := r.Reload(); err != nil {
			a.log.Warn(logger.CategoryService, "web server reload failed", "service", name, "error", err)
		}
	}
}

func (a *Application) uniqueDomainForProject(name string) string {
	base := project.Slug(name)
	cand := base + ".test"
	if a.SiteManager == nil {
		return cand
	}
	for i := 2; ; i++ {
		existing, err := a.SiteManager.GetByDomain(cand)
		if err != nil || existing == nil {
			return cand
		}
		cand = fmt.Sprintf("%s-%d.test", base, i)
	}
}

func (a *Application) ensureProjectDefaultSite(p *project.Project) {
	if a.db == nil || a.SiteManager == nil || p == nil || p.ID <= 0 {
		return
	}
	if optOut, _ := a.db.GetSetting(projectDomainOptOutKey(p.ID)); optOut == "1" {
		return
	}
	if existing, err := a.SiteManager.GetByProject(p.ID); err == nil && existing != nil {
		return
	}

	s := &site.Site{
		Name:         p.Name,
		Domain:       a.uniqueDomainForProject(p.Name),
		DocumentRoot: project.SuggestDocumentRoot(p.Path, p.Type),
		ProjectID:    p.ID,
		WebServer:    a.defaultWebServer(),
	}
	rb, err := a.SiteManager.PrepareVhost(s)
	if err != nil {
		a.log.Warn(logger.CategoryService, "failed to prepare default project vhost", "project", p.Name, "error", err)
		return
	}
	if err := a.SiteManager.SaveRecord(s); err != nil {
		_ = rb()
		a.log.Warn(logger.CategoryDatabase, "failed to save default project site", "project", p.Name, "error", err)
		return
	}
}

// ScanProjects discovers projects in www/ and auto-provisions *.test domains for new ones.
func (a *Application) ScanProjects() ([]*project.Project, error) {
	wwwPath := a.paths.WWW()
	scanned, err := a.ProjectManager.ScanDirectory(wwwPath)
	if err != nil {
		return nil, fmt.Errorf("failed to scan projects directory: %w", err)
	}

	if a.db != nil {
		for _, p := range scanned {
			id, err := a.db.SaveProjectReturningID(p.Name, p.Path, p.Type)
			if err != nil {
				a.log.Warn(logger.CategoryDatabase, "failed to save project to DB", "path", p.Path, "error", err)
				continue
			}
			a.ProjectManager.SetID(p.Path, id)
			a.ensureProjectDefaultSite(p)
		}
		if err := a.SyncHosts(); err != nil {
			a.log.Warn(logger.CategoryService, "hosts sync after project scan failed", "error", err)
		}
		a.reloadWebServer("apache")
		a.reloadWebServer("nginx")
	}

	return a.ListProjects()
}

// ListProjects reconciles tracked projects with disk and returns them.
func (a *Application) ListProjects() ([]*project.Project, error) {
	if a.db != nil {
		records, err := a.db.GetAllProjects()
		if err == nil {
			for _, rec := range records {
				if _, err := os.Stat(rec.Path); os.IsNotExist(err) {
					_ = a.SiteManager.RemoveByProject(int64(rec.ID))
					_ = a.db.DeleteProjectByPath(rec.Path)
					a.ProjectManager.Remove(rec.Path)
					continue
				}

				if _, exists := a.ProjectManager.Get(rec.Path); !exists {
					_, _ = a.ProjectManager.Add(rec.Path)
				}
				a.ProjectManager.SetID(rec.Path, int64(rec.ID))
			}
		}
	}

	return a.ProjectManager.List(), nil
}

// ListProjectDetails returns all tracked projects paired with their virtual host site, if any.
func (a *Application) ListProjectDetails() ([]ProjectDetails, error) {
	projects, err := a.ListProjects()
	if err != nil {
		return nil, err
	}
	out := make([]ProjectDetails, 0, len(projects))
	for _, p := range projects {
		var s *site.Site
		if a.SiteManager != nil && p.ID > 0 {
			s, _ = a.SiteManager.GetByProject(p.ID)
		}
		out = append(out, ProjectDetails{Project: p, Site: s})
	}
	return out, nil
}

// AddProject tracks a directory on disk and auto-provisions its *.test domain.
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
		id, err := a.db.SaveProjectReturningID(p.Name, p.Path, p.Type)
		if err != nil {
			a.log.Warn(logger.CategoryDatabase, "failed to persist project to DB", "path", p.Path, "error", err)
		} else {
			a.ProjectManager.SetID(p.Path, id)
			a.ensureProjectDefaultSite(p)
			if err := a.SyncHosts(); err != nil {
				a.log.Warn(logger.CategoryService, "hosts sync after adding project failed", "error", err)
			}
			a.reloadWebServer("apache")
			a.reloadWebServer("nginx")
		}
	}

	return p, nil
}

// RemoveProject untracks a project and removes its managed vhost/hosts entry without deleting project files.
func (a *Application) RemoveProject(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}

	var projID int64
	if p, ok := a.ProjectManager.Get(absPath); ok {
		projID = p.ID
	} else if a.db != nil {
		if rec, err := a.db.GetProjectByPath(absPath); err == nil && rec != nil {
			projID = int64(rec.ID)
		}
	}

	var prevServer string
	if a.SiteManager != nil && projID > 0 {
		if s, _ := a.SiteManager.GetByProject(projID); s != nil {
			prevServer = s.WebServer
		}
		if err := a.SiteManager.RemoveByProject(projID); err != nil {
			return fmt.Errorf("failed to remove project site: %w", err)
		}
	}

	a.ProjectManager.Remove(absPath)

	if a.db != nil {
		if projID > 0 {
			_ = a.db.DeleteSetting(projectDomainOptOutKey(projID))
		}
		if err := a.db.DeleteProjectByPath(absPath); err != nil {
			return fmt.Errorf("failed to delete project from DB: %w", err)
		}
	}

	if prevServer != "" {
		a.reloadWebServer(prevServer)
		_ = a.SyncHosts()
	}

	return nil
}

func (a *Application) resolveProjectByPath(path string) (*project.Project, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}
	if _, err := a.ListProjects(); err != nil {
		return nil, err
	}
	p, ok := a.ProjectManager.Get(absPath)
	if !ok {
		return nil, fmt.Errorf("project not tracked: %s", absPath)
	}
	return p, nil
}

// GetProjectSettings returns the current vhost/domain settings for a project, or defaults if disabled.
func (a *Application) GetProjectSettings(path string) (ProjectSiteSettings, error) {
	p, err := a.resolveProjectByPath(path)
	if err != nil {
		return ProjectSiteSettings{}, err
	}
	if a.SiteManager != nil && p.ID > 0 {
		if s, err := a.SiteManager.GetByProject(p.ID); err == nil && s != nil {
			return ProjectSiteSettings{
				Enabled:         true,
				Domain:          s.Domain,
				DocumentRoot:    s.DocumentRoot,
				WebServer:       s.WebServer,
				PHPVersion:      s.PHPVersion,
				SSL:             s.SSLEnabled,
				Aliases:         append([]string(nil), s.Aliases...),
				ExtraDirectives: s.ExtraDirectives,
			}, nil
		}
	}
	return ProjectSiteSettings{
		Enabled:      false,
		Domain:       project.DefaultDomain(p.Name),
		DocumentRoot: project.SuggestDocumentRoot(p.Path, p.Type),
		WebServer:    a.defaultWebServer(),
		PHPVersion:   "",
	}, nil
}

// SaveProjectSettings updates or disables the virtual host configuration for a project.
// It validates the rendered config via httpd -t / nginx -t and rolls back on failure.
func (a *Application) SaveProjectSettings(path string, cfg ProjectSiteSettings) ([]string, error) {
	p, err := a.resolveProjectByPath(path)
	if err != nil {
		return nil, err
	}
	if a.SiteManager == nil {
		return nil, fmt.Errorf("site manager not initialized")
	}

	var prev *site.Site
	if p.ID > 0 {
		prev, _ = a.SiteManager.GetByProject(p.ID)
	}

	var warnings []string

	if !cfg.Enabled {
		if p.ID > 0 {
			if a.db != nil {
				_ = a.db.SetSetting(projectDomainOptOutKey(p.ID), "1")
			}
			if err := a.SiteManager.RemoveByProject(p.ID); err != nil {
				return nil, fmt.Errorf("disable project domain: %w", err)
			}
		}
		if prev != nil {
			a.reloadWebServer(prev.WebServer)
		}
		if err := a.SyncHosts(); err != nil {
			warnings = append(warnings, fmt.Sprintf("Hosts file was not updated (run as Administrator/root): %v", err))
		}
		return warnings, nil
	}

	docRoot := strings.TrimSpace(cfg.DocumentRoot)
	if docRoot == "" {
		docRoot = project.SuggestDocumentRoot(p.Path, p.Type)
	}
	absRoot, err := filepath.Abs(docRoot)
	if err != nil {
		return nil, fmt.Errorf("invalid document root %q: %w", docRoot, err)
	}
	info, err := os.Stat(absRoot)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("document root %s does not exist or is not a directory", absRoot)
	}
	if rel, err := filepath.Rel(p.Path, absRoot); err != nil || strings.HasPrefix(rel, "..") {
		return nil, fmt.Errorf("document root %s must be inside project directory %s", absRoot, p.Path)
	}

	if a.db != nil && p.ID > 0 {
		_ = a.db.DeleteSetting(projectDomainOptOutKey(p.ID))
	}

	s := &site.Site{
		Name:            p.Name,
		Domain:          cfg.Domain,
		DocumentRoot:    absRoot,
		ProjectID:       p.ID,
		WebServer:       cfg.WebServer,
		PHPVersion:      strings.TrimSpace(cfg.PHPVersion),
		SSLEnabled:      cfg.SSL,
		Aliases:         cfg.Aliases,
		ExtraDirectives: cfg.ExtraDirectives,
	}
	if prev != nil {
		s.ID = prev.ID
	}

	rollback, err := a.SiteManager.PrepareVhost(s)
	if err != nil {
		return nil, err
	}

	if err := a.configTestWebServer(s.WebServer); err != nil {
		_ = rollback()
		return nil, fmt.Errorf("%s configuration test failed: %w", s.WebServer, err)
	}

	if err := a.SiteManager.SaveRecord(s); err != nil {
		_ = rollback()
		return nil, err
	}

	if s.PHPVersion != "" && (a.isServiceRunning("apache") || a.isServiceRunning("nginx")) {
		if err := a.ensureVersionedPHPPool(s.PHPVersion); err != nil {
			warnings = append(warnings, fmt.Sprintf("PHP %s FastCGI pool could not start: %v", s.PHPVersion, err))
		}
	}

	if prev != nil && prev.WebServer != s.WebServer {
		a.reloadWebServer(prev.WebServer)
	}
	a.reloadWebServer(s.WebServer)

	if err := a.SyncHosts(); err != nil {
		warnings = append(warnings, fmt.Sprintf("Hosts file was not updated (run as Administrator/root): %v", err))
	}
	return warnings, nil
}

// OpenProjectFolder opens the project's base directory in the OS file explorer.
func (a *Application) OpenProjectFolder(path string) error {
	p, err := a.resolveProjectByPath(path)
	if err != nil {
		return err
	}
	return platform.OpenFolder(p.Path)
}

// OpenProjectInEditor opens the project's base directory in the configured or auto-detected code editor.
func (a *Application) OpenProjectInEditor(path string) error {
	p, err := a.resolveProjectByPath(path)
	if err != nil {
		return err
	}
	return platform.OpenInEditor(a.EditorCommand(), p.Path)
}

// OpenProjectURL opens the project's configured *.test URL in the system browser.
func (a *Application) OpenProjectURL(path string) error {
	cfg, err := a.GetProjectSettings(path)
	if err != nil {
		return err
	}
	if !cfg.Enabled || cfg.Domain == "" {
		return fmt.Errorf("no domain enabled for project")
	}
	scheme := "http"
	if cfg.SSL {
		scheme = "https"
	}
	return platform.OpenURL(fmt.Sprintf("%s://%s", scheme, cfg.Domain))
}

// ProjectConfigFiles returns the .htaccess and rendered vhost config paths for a project.
func (a *Application) ProjectConfigFiles(path string) (htaccessPath, vhostPath, webServer string, err error) {
	p, err := a.resolveProjectByPath(path)
	if err != nil {
		return "", "", "", err
	}
	cfg, err := a.GetProjectSettings(p.Path)
	if err != nil {
		return "", "", "", err
	}
	docRoot := cfg.DocumentRoot
	if docRoot == "" {
		docRoot = project.SuggestDocumentRoot(p.Path, p.Type)
	}
	htaccessPath = filepath.Join(docRoot, ".htaccess")
	webServer = cfg.WebServer
	if cfg.Enabled && a.SiteManager != nil {
		vhostPath = a.SiteManager.VhostPath(cfg.WebServer, cfg.Domain)
	}
	return htaccessPath, vhostPath, webServer, nil
}

// OpenProjectConfigInEditor opens either the project's .htaccess or its rendered Apache/Nginx vhost file in the code editor.
func (a *Application) OpenProjectConfigInEditor(path, kind string) error {
	htaccessPath, vhostPath, webServer, err := a.ProjectConfigFiles(path)
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "htaccess":
		if _, err := os.Stat(htaccessPath); os.IsNotExist(err) {
			if err := os.MkdirAll(filepath.Dir(htaccessPath), 0o755); err != nil {
				return fmt.Errorf("create document root: %w", err)
			}
			starter := "# Apache .htaccess managed by developer\nRewriteEngine On\n"
			if err := os.WriteFile(htaccessPath, []byte(starter), 0o644); err != nil {
				return fmt.Errorf("create .htaccess: %w", err)
			}
		}
		return platform.OpenInEditor(a.EditorCommand(), htaccessPath)
	case "vhost":
		if vhostPath == "" {
			return fmt.Errorf("enable the project domain first to generate its %s config", webServer)
		}
		return platform.OpenInEditor(a.EditorCommand(), vhostPath)
	default:
		return fmt.Errorf("unknown config kind %q (want htaccess or vhost)", kind)
	}
}

// DetectedEditors returns all code editors auto-detected on the machine.
func (a *Application) DetectedEditors() []platform.EditorInfo {
	return platform.DetectEditors()
}

// EditorCommand returns the user-configured editor command override, if any.
func (a *Application) EditorCommand() string {
	if a.db == nil {
		return ""
	}
	val, err := a.db.GetSetting(settingEditorCommand)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(val)
}

// SetEditorCommand saves or clears the user-configured code editor command.
func (a *Application) SetEditorCommand(cmd string) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized")
	}
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return a.db.DeleteSetting(settingEditorCommand)
	}
	if _, err := platform.ResolveEditor(cmd); err != nil {
		return err
	}
	return a.db.SetSetting(settingEditorCommand, cmd)
}
