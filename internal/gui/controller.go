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
	services    map[string]serviceInfo
	php         string
	phpVersions []string
	projects    []projectInfo
	paths       map[string]string
	autostart   autostartInfo
	logs        map[string]logDoc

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
		"mariadb":       filepath.Join(p.MariaDBLogs(), "error.log"),
		"mysql":         filepath.Join(p.MySQLLogs(), "error.log"),
	}

	services := make(map[string]serviceInfo, len(serviceOrder))
	for _, id := range serviceOrder {
		services[id] = serviceInfo{
			ID:     id,
			Name:   serviceLabel(id),
			Status: "Unknown",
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
		Services:       make(map[string]serviceInfo, len(c.state.services)),
		PHP:            c.state.php,
		PHPVersions:    append([]string(nil), c.state.phpVersions...),
		Projects:       append([]projectInfo(nil), c.state.projects...),
		Paths:          copyStrings(c.state.paths),
		AutoStart:      c.state.autostart,
		Logs:           make(map[string]logDoc, len(c.state.logs)),
		LogPaths:       copyStrings(c.logPaths),
		StatusLoaded:   c.state.statusLoaded,
		VersionsLoaded: c.state.versionsLoaded,
		ProjectsLoaded: c.state.projectsLoaded,
	}
	s.AutoStart.Services = append([]string(nil), c.state.autostart.Services...)
	for k, v := range c.state.services {
		v.Versions = append([]string(nil), v.Versions...)
		s.Services[k] = v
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
	c.state.statusLoaded = true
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
	c.state.versionsLoaded = true
}

func (c *controller) refreshProjects() error {
	projects, err := c.app.ListProjects()
	if err != nil {
		return err
	}

	list := make([]projectInfo, 0, len(projects))
	for _, p := range projects {
		list = append(list, projectInfo{Name: p.Name, Path: p.Path, Type: p.Type})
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
