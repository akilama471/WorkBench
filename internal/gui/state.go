package gui

import (
	"sort"
	"strconv"
	"strings"
)

type pageID int

const (
	pageDashboard pageID = iota
	pageServices
	pageProjects
	pageInstall
	pageLogs
	pageSettings
)

var serviceOrder = []string{"apache", "nginx", "mariadb", "mysql", "mailpit"}

var runtimeOrder = []string{"php", "node", "python"}

type runtimeInfo struct {
	ID        string
	Name      string
	Installed bool
	Active    string
	Versions  []string
}

type serviceInfo struct {
	ID        string
	Name      string
	Installed bool
	Status    string
	Port      int
	Version   string
	Versions  []string
}

type projectInfo struct {
	Name            string
	Path            string
	Type            string
	DomainEnabled   bool
	Domain          string
	WebServer       string
	PHPVersion      string
	DocumentRoot    string
	RunningDirs     []string
	SSL             bool
	Aliases         []string
	ExtraDirectives string
}

type logDoc struct {
	Lines   []string
	Missing bool
	Err     string
	Loaded  bool
}

type autostartInfo struct {
	Loaded   bool
	Enabled  bool
	DelaySec int
	Services []string
	Err      string
}

type catalogInfo struct {
	ID        string
	Name      string
	Version   string
	Type      string
	Platform  string
	Arch      string
	Size      int64
	Installed bool
}

// snapshot is an immutable view of backend state produced by the controller.
// The UI only ever reads from it; it is never mutated after being sent.
type snapshot struct {
	Services            map[string]serviceInfo
	Runtimes            map[string]runtimeInfo
	PhpMyAdminInstalled bool
	PHP                 string
	PHPVersions         []string
	Projects            []projectInfo
	Paths               map[string]string
	AutoStart           autostartInfo
	EditorCommand       string
	DetectedEditors     []string
	Logs                map[string]logDoc
	LogPaths            map[string]string
	Catalog             []catalogInfo

	StatusLoaded   bool
	VersionsLoaded bool
	ProjectsLoaded bool
	CatalogLoaded  bool
}

func emptySnapshot() *snapshot {
	return &snapshot{
		Services: make(map[string]serviceInfo),
		Runtimes: make(map[string]runtimeInfo),
		Paths:    make(map[string]string),
		Logs:     make(map[string]logDoc),
		LogPaths: make(map[string]string),
	}
}

func (s *snapshot) runtime(id string) runtimeInfo {
	if s == nil {
		return runtimeInfo{ID: id, Name: serviceLabel(id)}
	}
	if r, ok := s.Runtimes[id]; ok {
		return r
	}
	return runtimeInfo{ID: id, Name: serviceLabel(id)}
}

func (s *snapshot) service(id string) serviceInfo {
	if s == nil {
		return serviceInfo{ID: id}
	}
	return s.Services[id]
}

func (s *snapshot) runningCount() int {
	n := 0
	for _, id := range serviceOrder {
		if s.service(id).Status == "Running" {
			n++
		}
	}
	return n
}

func (s *snapshot) installedCount() int {
	n := 0
	for _, id := range serviceOrder {
		if s.service(id).Installed {
			n++
		}
	}
	return n
}

func (s *snapshot) projectList() []projectInfo {
	if s == nil {
		return nil
	}
	return s.Projects
}

func (s *snapshot) log(id string) logDoc {
	if s == nil {
		return logDoc{}
	}
	return s.Logs[id]
}

// catalogFor returns the catalog entries for a package/service ID.
func (s *snapshot) catalogFor(id string) []catalogInfo {
	if s == nil {
		return nil
	}
	out := make([]catalogInfo, 0, 4)
	for _, item := range s.Catalog {
		if item.ID == id {
			out = append(out, item)
		}
	}
	return out
}

func serviceLabel(id string) string {
	switch id {
	case "apache":
		return "Apache"
	case "nginx":
		return "Nginx"
	case "mariadb":
		return "MariaDB"
	case "mysql":
		return "MySQL"
	case "mailpit":
		return "Mailpit"
	case "php":
		return "PHP"
	case "node":
		return "Node.js"
	case "python":
		return "Python"
	case "phpmyadmin":
		return "phpMyAdmin"
	default:
		return id
	}
}

func isRunning(status string) bool {
	return strings.EqualFold(status, "Running")
}

func isTransitional(status string) bool {
	return strings.EqualFold(status, "Starting") || strings.EqualFold(status, "Stopping")
}

// sortVersions orders version directory names newest-first using numeric
// component comparison, so "8.4.10" sorts above "8.4.9".
func sortVersions(versions []string) []string {
	out := append([]string(nil), versions...)
	sort.SliceStable(out, func(i, j int) bool {
		return compareVersions(out[i], out[j]) > 0
	})
	return out
}

func compareVersions(a, b string) int {
	pa := strings.FieldsFunc(a, func(r rune) bool { return r == '.' || r == '-' || r == '_' })
	pb := strings.FieldsFunc(b, func(r rune) bool { return r == '.' || r == '-' || r == '_' })
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		var ta, tb string
		if i < len(pa) {
			num, used := leadingNumber(pa[i])
			va, ta = num, pa[i][used:]
		}
		if i < len(pb) {
			num, used := leadingNumber(pb[i])
			vb, tb = num, pb[i][used:]
		}
		if va != vb {
			if va < vb {
				return -1
			}
			return 1
		}
		// Fall back to lexical comparison of the non-numeric tails.
		if ta != tb {
			if ta < tb {
				return -1
			}
			return 1
		}
	}
	return strings.Compare(a, b)
}

func leadingNumber(s string) (int, int) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, 0
	}
	n, _ := strconv.Atoi(s[:i])
	return n, i
}

func containsFold(list []string, want string) bool {
	for _, v := range list {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}
