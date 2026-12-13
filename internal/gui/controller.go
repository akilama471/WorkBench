package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/app"

	backend "github.com/akilama471/WorkBench/internal/app"
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/platform"
	"github.com/akilama471/WorkBench/internal/project"
	"github.com/akilama471/WorkBench/internal/winsvc"
)

// outcome describes the user-visible result of a queued task.
type outcome struct {
	err     error
	success string
	info    string
}

type ctrlEvent struct {
	snapshot *snapshot
	key      string
	result   *outcome
}

type task struct {
	key string
	run func(*controller) *outcome
}

type ctrlState struct {
	services        map[string]serviceInfo
	runtimes        map[string]runtimeInfo
	pmaInstalled    bool
	php             string
	phpVersions     []string
	projects        []projectInfo
	paths           map[string]string
	autostart       autostartInfo
	editorCommand   string
	detectedEditors []string
	logs            map[string]logDoc

	statusLoaded   bool
	versionsLoaded bool
	projectsLoaded bool
}

// controller serialises every backend call onto one goroutine. Several
// backend components (service status, the project map) are not safe for
// concurrent use, so the UI must never call into them directly.
type controller struct {
	app    *backend.Application
	window *app.Window

	tasks   chan task
	events  chan ctrlEvent
	done    chan struct{}
	stopped chan struct{}
	once    sync.Once

	state    *ctrlState
	logPaths map[string]string
}

func newController(w *app.Window, a *backend.Application) *controller {
	p := a.Paths()

	paths := map[string]string{
		"Root":           p.Root(),
		"Binaries":       p.Bin(),
		"Projects (www)": p.WWW(),
		"Config":         p.Etc(),
		"Logs":           p.Logs(),
		"Database":       p.Database(),
	}

	logPaths := map[string]string{
		"application":   filepath.Join(p.Logs(), "workbench.log"),
		"apache_error":  filepath.Join(p.ApacheLogs(), "error.log"),
		"apache_access": filepath.Join(p.ApacheLogs(), "access.log"),
		"nginx_error":   filepath.Join(p.NginxLogs(), "error.log"),
		"nginx_access":  filepath.Join(p.NginxLogs(), "access.log"),
		"mariadb":       filepath.Join(p.MariaDBLogs(), "error.log"),
		"mysql":         filepath.Join(p.MySQLLogs(), "error.log"),
		"mailpit":       filepath.Join(p.Logs(), "mailpit", "mailpit.out.log"),
	}

	services := make(map[string]serviceInfo, len(serviceOrder))
	for _, id := range serviceOrder {
		services[id] = serviceInfo{
			ID:     id,
			Name:   serviceLabel(id),
			Status: "Unknown",
		}
	}

	runtimes := make(map[string]runtimeInfo, len(runtimeOrder))
	for _, id := range runtimeOrder {
		runtimes[id] = runtimeInfo{
			ID:   id,
			Name: serviceLabel(id),
		}
	}

	return &controller{
		app:     a,
		window:  w,
		tasks:   make(chan task, 128),
		events:  make(chan ctrlEvent, 128),
		done:    make(chan struct{}),
		stopped: make(chan struct{}),
		state: &ctrlState{
			services: services,
			runtimes: runtimes,
			paths:    paths,
			logs:     make(map[string]logDoc),
		},
		logPaths: logPaths,
	}
}

func (c *controller) start() {
	go c.loop()
}

func (c *controller) stop() {
	c.once.Do(func() { close(c.done) })
	<-c.stopped
}

func (c *controller) submit(key string, run func(*controller) *outcome) {
	t := task{key: key, run: run}
	select {
	case c.tasks <- t:
	case <-c.done:
	}
}

func (c *controller) loop() {
	defer close(c.stopped)
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.done:
			return
		case t := <-c.tasks:
			out := c.runTask(t)
			c.emit(ctrlEvent{snapshot: c.snapshot(), key: t.key, result: out})
		case <-ticker.C:
			c.refreshStatuses()
			c.emit(ctrlEvent{snapshot: c.snapshot()})
		}
	}
}

func (c *controller) runTask(t task) (out *outcome) {
	if t.run == nil {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			out = &outcome{err: fmt.Errorf("unexpected backend error: %v", r)}
		}
	}()
	return t.run(c)
}

func (c *controller) emit(ev ctrlEvent) {
	select {
	case c.events <- ev:
		c.window.Invalidate()
	case <-c.done:
	}
}

func (c *controller) snapshot() *snapshot {
	s := &snapshot{
		Services:            make(map[string]serviceInfo, len(c.state.services)),
		Runtimes:            make(map[string]runtimeInfo, len(c.state.runtimes)),
		PhpMyAdminInstalled: c.state.pmaInstalled,
		PHP:                 c.state.php,
		PHPVersions:         append([]string(nil), c.state.phpVersions...),
		Projects:            append([]projectInfo(nil), c.state.projects...),
		Paths:               copyStrings(c.state.paths),
		AutoStart:           c.state.autostart,
		EditorCommand:       c.state.editorCommand,
		DetectedEditors:     append([]string(nil), c.state.detectedEditors...),
		Logs:                make(map[string]logDoc, len(c.state.logs)),
		LogPaths:            copyStrings(c.logPaths),
		StatusLoaded:        c.state.statusLoaded,
		VersionsLoaded:      c.state.versionsLoaded,
		ProjectsLoaded:      c.state.projectsLoaded,
		Catalog:             buildCatalog(c.app),
		CatalogLoaded:       true,
	}
	s.AutoStart.Services = append([]string(nil), c.state.autostart.Services...)
	for k, v := range c.state.services {
		v.Versions = append([]string(nil), v.Versions...)
		s.Services[k] = v
	}
	for k, v := range c.state.runtimes {
		v.Versions = append([]string(nil), v.Versions...)
		s.Runtimes[k] = v
	}
	for k, v := range c.state.logs {
		v.Lines = append([]string(nil), v.Lines...)
		s.Logs[k] = v
	}
	return s
}

func copyStrings(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// --- refresh tasks ---------------------------------------------------------

func (c *controller) refreshStatuses() {
	for _, id := range serviceOrder {
		info := c.state.services[id]
		svc, err := c.app.ServiceManager.GetService(id)
		if err != nil {
			info.Installed = false
			info.Status = "Not installed"
			info.Version = ""
			c.state.services[id] = info
			continue
		}

		info.Installed = svc.IsInstalled()
		info.Port = svc.Port()
		if info.Installed {
			info.Status = svc.Status().String()
			if v, err := c.app.CurrentServiceVersion(id); err == nil && v != "" && v != "none" {
				info.Version = v
			}
		} else {
			info.Status = "Not installed"
			info.Version = ""
		}
		c.state.services[id] = info
	}

	if v, err := c.app.CurrentPHPVersion(); err == nil && v != "none" {
		c.state.php = v
	} else {
		c.state.php = ""
	}
	c.refreshRuntimes()
	c.state.pmaInstalled = c.app.PhpMyAdmin != nil && c.app.PhpMyAdmin.IsInstalled()
	c.state.statusLoaded = true
}

func (c *controller) refreshRuntimes() {
	phpRT := c.state.runtimes["php"]
	phpRT.ID = "php"
	phpRT.Name = "PHP"
	if vers, err := c.app.ListPHPVersions(); err == nil {
		phpRT.Versions = sortVersions(vers)
		phpRT.Installed = len(phpRT.Versions) > 0
	}
	phpRT.Active = c.state.php
	c.state.runtimes["php"] = phpRT

	nodeRT := c.state.runtimes["node"]
	nodeRT.ID = "node"
	nodeRT.Name = "Node.js"
	if vers, err := c.app.ListNodeVersions(); err == nil {
		nodeRT.Versions = sortVersions(vers)
		nodeRT.Installed = len(nodeRT.Versions) > 0
	}
	if active, err := c.app.NodeRuntime.ActiveVersion(); err == nil && active != nil {
		nodeRT.Active = active.Version
	} else {
		nodeRT.Active = ""
	}
	c.state.runtimes["node"] = nodeRT

	pyRT := c.state.runtimes["python"]
	pyRT.ID = "python"
	pyRT.Name = "Python"
	if vers, err := c.app.ListPythonVersions(); err == nil {
		pyRT.Versions = sortVersions(vers)
		pyRT.Installed = len(pyRT.Versions) > 0
	}
	if active, err := c.app.PythonRuntime.ActiveVersion(); err == nil && active != nil {
		pyRT.Active = active.Version
	} else {
		pyRT.Active = ""
	}
	c.state.runtimes["python"] = pyRT
}

func (c *controller) refreshVersions() {
	for _, id := range serviceOrder {
		info := c.state.services[id]
		if versions, err := c.app.ListServiceVersions(id); err == nil {
			info.Versions = sortVersions(versions)
		} else {
			info.Versions = nil
		}
		c.state.services[id] = info
	}

	if versions, err := c.app.ListPHPVersions(); err == nil {
		c.state.phpVersions = sortVersions(versions)
	} else {
		c.state.phpVersions = nil
	}
	c.refreshRuntimes()
	c.state.versionsLoaded = true
}

func (c *controller) refreshProjects() error {
	details, err := c.app.ListProjectDetails()
	if err != nil {
		return err
	}

	list := make([]projectInfo, 0, len(details))
	for _, d := range details {
		p := d.Project
		item := projectInfo{
			Name: p.Name,
			Path: p.Path,
			Type: p.Type,
		}
		if d.Site != nil {
			item.DomainEnabled = true
			item.Domain = d.Site.Domain
			item.WebServer = d.Site.WebServer
			item.PHPVersion = d.Site.PHPVersion
			item.DocumentRoot = d.Site.DocumentRoot
			item.SSL = d.Site.SSLEnabled
			item.Aliases = append([]string(nil), d.Site.Aliases...)
			item.ExtraDirectives = d.Site.ExtraDirectives
		} else if def, err := c.app.GetProjectSettings(p.Path); err == nil {
			item.Domain = def.Domain
			item.WebServer = def.WebServer
			item.DocumentRoot = def.DocumentRoot
		}
		if dirs, err := project.ListSubdirectories(p.Path); err == nil {
			item.RunningDirs = dirs
		}
		list = append(list, item)
	}
	sort.SliceStable(list, func(i, j int) bool {
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})

	c.state.projects = list
	c.state.projectsLoaded = true
	return nil
}

func (c *controller) refreshAutoStart() {
	info := autostartInfo{Loaded: true, Enabled: winsvc.IsServiceInstalled()}
	if info.Enabled {
		delayMs, services, err := winsvc.GetServiceConfig()
		if err != nil {
			info.Err = err.Error()
		} else {
			info.DelaySec = delayMs / 1000
			info.Services = services
		}
	}
	c.state.autostart = info
	c.state.editorCommand = c.app.EditorCommand()
	eds := c.app.DetectedEditors()
	names := make([]string, 0, len(eds))
	for _, e := range eds {
		names = append(names, e.Name)
	}
	c.state.detectedEditors = names
}

func (c *controller) readLog(id string) {
	path := c.logPaths[id]
	doc := logDoc{Loaded: true}

	data, err := filesystem.ReadLastBytes(path, 64*1024)
	switch {
	case err == nil:
		doc.Lines = logLines(data, 200)
	case errors.Is(err, os.ErrNotExist):
		doc.Missing = true
	default:
		doc.Err = err.Error()
	}

	c.state.logs[id] = doc
}

func logLines(data []byte, maxLines int) []string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines
}

// --- action tasks ----------------------------------------------------------

func (c *controller) startService(id string) *outcome {
	err := c.app.StartService(id)
	c.refreshStatuses()
	if err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: serviceLabel(id) + " started."}
}

func (c *controller) stopService(id string) *outcome {
	err := c.app.StopService(id)
	c.refreshStatuses()
	if err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: serviceLabel(id) + " stopped."}
}

func (c *controller) restartService(id string) *outcome {
	err := c.app.RestartService(id)
	c.refreshStatuses()
	if err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: serviceLabel(id) + " restarted."}
}

func (c *controller) startAll() *outcome {
	started := 0
	var failures []string

	for _, id := range serviceOrder {
		info := c.state.services[id]
		if !info.Installed || info.Status == "Running" {
			continue
		}
		if id == "mariadb" && c.state.services["mysql"].Status == "Running" {
			continue
		}
		if id == "mysql" && c.state.services["mariadb"].Status == "Running" {
			continue
		}
		if err := c.app.StartService(id); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", serviceLabel(id), err))
		} else {
			started++
		}
	}

	c.refreshStatuses()
	if len(failures) > 0 {
		return &outcome{err: fmt.Errorf("%s", strings.Join(failures, "; "))}
	}
	if started == 0 {
		return &outcome{info: "All installed services are already running."}
	}
	return &outcome{success: fmt.Sprintf("Started %d service(s).", started)}
}

func (c *controller) switchVersion(id, version string) *outcome {
	err := c.app.SwitchServiceVersion(id, version)
	c.refreshStatuses()
	c.refreshVersions()
	if err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: fmt.Sprintf("%s switched to %s.", serviceLabel(id), version)}
}

func (c *controller) switchPHP(version string) *outcome {
	err := c.app.SwitchPHPVersion(version)
	c.refreshStatuses()
	c.refreshVersions()
	if err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: "Active PHP runtime switched to " + version + "."}
}

func (c *controller) addProject(path string) *outcome {
	p, err := c.app.AddProject(path)
	if err != nil {
		return &outcome{err: err}
	}
	if err := c.refreshProjects(); err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: fmt.Sprintf("Added project %q.", p.Name)}
}

func (c *controller) removeProject(path string) *outcome {
	name := filepath.Base(path)
	if err := c.app.RemoveProject(path); err != nil {
		return &outcome{err: err}
	}
	if err := c.refreshProjects(); err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: fmt.Sprintf("Removed %q from WorkBench. Files on disk were not touched.", name)}
}

func (c *controller) scanProjects() *outcome {
	if _, err := c.app.ScanProjects(); err != nil {
		return &outcome{err: err}
	}
	if err := c.refreshProjects(); err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: fmt.Sprintf("Scan complete. %d project(s) tracked.", len(c.state.projects))}
}

func (c *controller) installPackage(kind, zipPath string) *outcome {
	version, err := c.app.InstallPackage(kind, zipPath)
	c.refreshStatuses()
	c.refreshVersions()
	if err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: fmt.Sprintf("Installed %s %s.", serviceLabel(kind), version)}
}

func (c *controller) installCatalogPackage(kind, version string) *outcome {
	installed, err := c.app.InstallCatalogPackage(kind, version)
	c.refreshStatuses()
	c.refreshVersions()
	if err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: fmt.Sprintf("Installed %s %s from the package catalog.", serviceLabel(kind), installed)}
}

func buildCatalog(a *backend.Application) []catalogInfo {
	packages := a.CatalogPackages()
	catalog := make([]catalogInfo, 0, len(packages))
	for _, p := range packages {
		catalog = append(catalog, catalogInfo{
			ID:        p.ID,
			Name:      p.Name,
			Version:   p.Version,
			Type:      p.Type,
			Platform:  p.Platform,
			Arch:      p.Arch,
			Size:      p.Size,
			Installed: p.Installed,
		})
	}
	return catalog
}

func (c *controller) applyAutoStart(enabled bool, delaySec int, services []string) *outcome {
	var err error
	if enabled {
		err = EnableAutoStart(strconv.Itoa(delaySec), services)
	} else {
		err = DisableAutoStart()
	}
	if err != nil {
		return &outcome{err: err}
	}

	c.scheduleAutoStartRefresh()

	if enabled {
		return &outcome{success: "Auto-start enabled. Approve the administrator prompt if it appears."}
	}
	return &outcome{success: "Auto-start disabled. Approve the administrator prompt if it appears."}
}

func (c *controller) scheduleAutoStartRefresh() {
	go func() {
		timer := time.NewTimer(2500 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-c.done:
			return
		}
		c.submit("refresh:autostart", func(c *controller) *outcome {
			c.refreshAutoStart()
			return nil
		})
	}()
}

func (c *controller) switchRuntimeVersion(id, version string) *outcome {
	var err error
	switch id {
	case "php":
		err = c.app.SwitchPHPVersion(version)
	case "node":
		err = c.app.SwitchNodeVersion(version)
	case "python":
		err = c.app.SwitchPythonVersion(version)
	default:
		err = fmt.Errorf("unknown runtime %s", id)
	}
	c.refreshStatuses()
	c.refreshVersions()
	if err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: fmt.Sprintf("%s switched to %s.", serviceLabel(id), version)}
}

func (c *controller) configurePhpMyAdmin() *outcome {
	if err := c.app.ConfigurePhpMyAdmin(3306, "apache", false); err != nil {
		return &outcome{err: err}
	}
	return &outcome{success: "phpMyAdmin configured: phpmyadmin.test and localhost/phpmyadmin."}
}

func (c *controller) openConfig(id string) *outcome {
	p := c.app.Paths()
	var candidates []string
	switch id {
	case "apache":
		candidates = []string{filepath.Join(p.ApacheConfig(), "httpd.conf"), p.ApacheConfig()}
	case "nginx":
		candidates = []string{filepath.Join(p.NginxConfig(), "nginx.conf"), p.NginxConfig()}
	case "mariadb":
		candidates = []string{filepath.Join(p.MariaDBConfig(), "my.ini"), filepath.Join(p.MariaDBConfig(), "my.cnf"), p.MariaDBConfig()}
	case "mysql":
		candidates = []string{filepath.Join(p.MySQLConfig(), "my.ini"), filepath.Join(p.MySQLConfig(), "my.cnf"), p.MySQLConfig()}
	case "mailpit":
		candidates = []string{p.MailpitConfig(), p.MailpitLogs()}
	case "php":
		candidates = []string{filepath.Join(p.ActivePHP(), "php.ini"), p.PHPConfig(), filepath.Join(p.Bin(), "php")}
	case "node":
		candidates = []string{p.ActiveNode(), filepath.Join(p.Bin(), "node")}
	case "python":
		candidates = []string{p.ActivePython(), filepath.Join(p.Bin(), "python")}
	case "phpmyadmin":
		if dir := c.app.PhpMyAdmin.InstallDir(); dir != "" {
			candidates = []string{filepath.Join(dir, "config.inc.php"), dir}
		}
		candidates = append(candidates, p.PhpMyAdminDir())
	default:
		return &outcome{err: fmt.Errorf("no config path for %s", id)}
	}

	target := ""
	for _, cand := range candidates {
		if _, err := os.Stat(cand); err == nil {
			target = cand
			break
		}
	}
	if target == "" {
		// Create the fallback config folder so the user can still open it.
		target = candidates[len(candidates)-1]
		if err := os.MkdirAll(target, 0o755); err != nil {
			return &outcome{err: fmt.Errorf("create config dir: %w", err)}
		}
	}

	if err := platform.OpenPath(target); err != nil {
		return &outcome{err: err}
	}
	return &outcome{info: fmt.Sprintf("Opened %s config.", serviceLabel(id))}
}

func (c *controller) openProjectFolder(path string) *outcome {
	if err := c.app.OpenProjectFolder(path); err != nil {
		return &outcome{err: err}
	}
	return nil
}

func (c *controller) openProjectEditor(path string) *outcome {
	if err := c.app.OpenProjectInEditor(path); err != nil {
		return &outcome{err: err}
	}
	return nil
}

func (c *controller) openProjectURL(path string) *outcome {
	if err := c.app.OpenProjectURL(path); err != nil {
		return &outcome{err: err}
	}
	return nil
}

func (c *controller) openProjectConfig(path, kind string) *outcome {
	if err := c.app.OpenProjectConfigInEditor(path, kind); err != nil {
		return &outcome{err: err}
	}
	return &outcome{info: fmt.Sprintf("Opened %s in editor.", kind)}
}

func (c *controller) saveProjectSettings(path string, cfg backend.ProjectSiteSettings) *outcome {
	warnings, err := c.app.SaveProjectSettings(path, cfg)
	if err != nil {
		return &outcome{err: err}
	}
	if err := c.refreshProjects(); err != nil {
		return &outcome{err: err}
	}
	if len(warnings) > 0 {
		return &outcome{info: strings.Join(warnings, " ")}
	}
	if cfg.Enabled {
		return &outcome{success: fmt.Sprintf("Saved %s (%s).", cfg.Domain, cfg.WebServer)}
	}
	return &outcome{success: "Disabled project domain."}
}

func (c *controller) saveEditorCommand(cmd string) *outcome {
	if err := c.app.SetEditorCommand(cmd); err != nil {
		return &outcome{err: err}
	}
	c.state.editorCommand = c.app.EditorCommand()
	if c.state.editorCommand == "" {
		return &outcome{success: "Code editor reset to auto-detect."}
	}
	return &outcome{success: "Code editor command saved."}
}
