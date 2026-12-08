package mariadb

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

const defaultPort = 3306

// Service supervises MariaDB using the shared service.Supervisor.
type Service struct {
	*service.Supervisor
	env *service.Env
	def *Definition
}

// NewService creates a supervised MariaDB service.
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

// IsInstalled reports whether a MariaDB binary directory exists.
func (s *Service) IsInstalled() bool {
	binDir, _ := s.def.resolveBinDir(s.env)
	info, err := os.Stat(binDir)
	return err == nil && info.IsDir()
}

// ErrorLogPath returns the MariaDB error log file path.
func (s *Service) ErrorLogPath() string {
	return filepath.Join(s.env.Paths.MariaDBLogs(), "error.log")
}

// DataDirectory returns the MariaDB data directory path.
func (s *Service) DataDirectory() string {
	return s.env.Paths.MariaDBData()
}

// SetPort configures the TCP port for MariaDB.
func (s *Service) SetPort(port int) {
	if s.env.Ports == nil {
		s.env.Ports = make(map[string]int)
	}
	s.env.Ports["tcp"] = port
}

// Definition declares MariaDB's lifecycle for service.Supervisor.
type Definition struct{}

func (d *Definition) ID() string   { return "mariadb" }
func (d *Definition) Name() string { return "MariaDB" }
func (d *Definition) Kind() service.Kind {
	return service.KindDatabase
}

func (d *Definition) Ports(env *service.Env) []service.PortSpec {
	return []service.PortSpec{{Name: "tcp", Port: env.Port("tcp", defaultPort)}}
}

func (d *Definition) Dependencies() []string { return nil }
func (d *Definition) Conflicts() []string    { return []string{"mysql"} }

func (d *Definition) resolveBinDir(env *service.Env) (string, string) {
	return common.ResolveActiveOrLatestBinDir(
		filepath.Join(env.Paths.Bin(), "mariadb"),
		filepath.Join(env.Paths.Active(), "mariadb"),
		filepath.Join("bin", "mariadbd.exe"),
		filepath.Join("bin", "mysqld.exe"),
		filepath.Join("bin", "mariadbd"),
		filepath.Join("bin", "mysqld"),
		"mariadbd.exe",
		"mysqld.exe",
	)
}

func (d *Definition) Resolve(env *service.Env) (*service.Installation, error) {
	binDir, ver := d.resolveBinDir(env)
	if info, err := os.Stat(binDir); err != nil || !info.IsDir() {
		return nil, service.ErrServiceNotInstalled
	}
	exe := common.ResolveExecutable(binDir,
		filepath.Join("bin", "mariadbd.exe"),
		filepath.Join("bin", "mysqld.exe"),
		"mariadbd.exe",
		"mysqld.exe",
		filepath.Join("bin", "mariadbd"),
		filepath.Join("bin", "mysqld"),
		"mariadbd",
		"mysqld",
	)
	if exe == "" {
		return nil, fmt.Errorf("MariaDB server executable not found in %s", binDir)
	}
	conf := common.ResolveExecutable(env.Paths.MariaDBConfig(), "my.ini", "my.cnf")
	return &service.Installation{
		BinDir:     binDir,
		Executable: exe,
		ConfigPath: conf,
		DataDir:    env.Paths.MariaDBData(),
		Version:    ver,
	}, nil
}

func (d *Definition) Prepare(env *service.Env, inst *service.Installation) error {
	if err := d.ensureConfig(env, inst); err != nil {
		return fmt.Errorf("prepare MariaDB config: %w", err)
	}

	dataDir := inst.DataDir
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	mysqlDir := filepath.Join(dataDir, "mysql")
	if info, err := os.Stat(mysqlDir); err == nil && info.IsDir() {
		return nil
	}

	if env.Log != nil {
		env.Log.Info(logger.CategoryService, "initializing MariaDB data directory", "dir", dataDir)
	}

	installExe := common.ResolveExecutable(inst.BinDir,
		filepath.Join("bin", "mariadb-install-db.exe"),
		filepath.Join("bin", "mysql_install_db.exe"),
		filepath.Join("bin", "mariadb-install-db"),
		filepath.Join("bin", "mysql_install_db"),
	)
	if installExe == "" {
		return fmt.Errorf("mariadb-install-db.exe or mysql_install_db.exe not found in %s", filepath.Join(inst.BinDir, "bin"))
	}

	out, err := env.Process.Run(process.StartConfig{
		Executable: installExe,
		Args:       []string{"--datadir=" + dataDir},
		Directory:  inst.BinDir,
		Timeout:    60 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("failed to initialize MariaDB data directory: %w (%s)", err, string(out))
	}
	return nil
}

func (d *Definition) Validate(env *service.Env, inst *service.Installation) error {
	return nil
}

func (d *Definition) Command(env *service.Env, inst *service.Installation) process.StartConfig {
	port := env.Port("tcp", defaultPort)
	var args []string
	// --defaults-file must be the very first argument for mariadbd/mysqld.
	if inst.ConfigPath != "" {
		args = append(args, "--defaults-file="+inst.ConfigPath)
	}
	args = append(args,
		"--datadir="+inst.DataDir,
		fmt.Sprintf("--port=%d", port),
		"--pid-file="+filepath.Join(inst.DataDir, "mariadb.pid"),
		"--log-error="+filepath.Join(env.Paths.MariaDBLogs(), "error.log"),
	)
	return process.StartConfig{
		Executable: inst.Executable,
		Args:       args,
		Directory:  inst.BinDir,
	}
}

func (d *Definition) Shutdown(env *service.Env, inst *service.Installation, pid int) error {
	if inst == nil {
		return fmt.Errorf("no installation")
	}
	adminExe := common.ResolveExecutable(inst.BinDir,
		filepath.Join("bin", "mariadb-admin.exe"),
		filepath.Join("bin", "mysqladmin.exe"),
		filepath.Join("bin", "mariadb-admin"),
		filepath.Join("bin", "mysqladmin"),
	)
	if adminExe == "" {
		return fmt.Errorf("mysqladmin not found")
	}
	port := env.Port("tcp", defaultPort)
	_, err := env.Process.Run(process.StartConfig{
		Executable: adminExe,
		Args: []string{
			"--protocol=tcp",
			fmt.Sprintf("-P%d", port),
			"-u", "root",
			"shutdown",
		},
		Directory: inst.BinDir,
		Timeout:   15 * time.Second,
	})
	return err
}

func (d *Definition) Probe(env *service.Env, inst *service.Installation) service.HealthProbe {
	return service.TCPProbe{Host: "127.0.0.1", Port: env.Port("tcp", defaultPort)}
}

func (d *Definition) PIDFile(env *service.Env, inst *service.Installation) string {
	return common.FindAnyPIDFile(env.Paths.MariaDBData(), "mariadb.pid")
}

func (d *Definition) Logs(env *service.Env) []service.LogSource {
	return []service.LogSource{
		{Name: "Error Log", Path: filepath.Join(env.Paths.MariaDBLogs(), "error.log")},
	}
}

const defaultMyINITmpl = `# Managed by WorkBench
[mysqld]
basedir={{.BaseDir}}
datadir={{.DataDir}}
port={{.Port}}
pid-file={{.PIDFile}}
log-error={{.ErrorLog}}
character-set-server=utf8mb4
collation-server=utf8mb4_unicode_ci

[client]
port={{.Port}}
`

func (d *Definition) ensureConfig(env *service.Env, inst *service.Installation) error {
	etcDir := env.Paths.MariaDBConfig()
	logsDir := env.Paths.MariaDBLogs()
	if err := os.MkdirAll(etcDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return err
	}

	confPath := common.ResolveExecutable(etcDir, "my.ini", "my.cnf")
	if confPath == "" {
		confPath = filepath.Join(etcDir, "my.ini")
	}

	port := env.Port("tcp", defaultPort)
	baseDir := filepath.ToSlash(inst.BinDir)
	dataDir := filepath.ToSlash(inst.DataDir)
	pidFile := filepath.ToSlash(filepath.Join(inst.DataDir, "mariadb.pid"))
	errLog := filepath.ToSlash(filepath.Join(logsDir, "error.log"))

	raw, err := os.ReadFile(confPath)
	if os.IsNotExist(err) {
		rendered, rErr := config.RenderTemplate("mariadb-my.ini", defaultMyINITmpl, struct {
			BaseDir  string
			DataDir  string
			Port     int
			PIDFile  string
			ErrorLog string
		}{
			BaseDir:  baseDir,
			DataDir:  dataDir,
			Port:     port,
			PIDFile:  pidFile,
			ErrorLog: errLog,
		})
		if rErr != nil {
			return rErr
		}
		if wErr := config.NewManager().Save(confPath, rendered); wErr != nil {
			return wErr
		}
		inst.ConfigPath = confPath
		return nil
	}
	if err != nil {
		return err
	}

	content := string(raw)
	updated := syncMariaDBINI(content, baseDir, dataDir, pidFile, errLog, port)
	if updated != content {
		if wErr := config.NewManager().Save(confPath, []byte(updated)); wErr != nil {
			return wErr
		}
	}
	inst.ConfigPath = confPath
	return nil
}

func syncMariaDBINI(content, baseDir, dataDir, pidFile, errLog string, port int) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	section := ""
	seen := map[string]bool{}

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section = strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(trimmed[:eq]))
		if section == "mysqld" {
			switch key {
			case "basedir":
				lines[i] = "basedir=" + baseDir
				seen["basedir"] = true
			case "datadir":
				lines[i] = "datadir=" + dataDir
				seen["datadir"] = true
			case "port":
				lines[i] = fmt.Sprintf("port=%d", port)
				seen["port"] = true
			case "pid-file":
				lines[i] = "pid-file=" + pidFile
				seen["pid-file"] = true
			case "log-error":
				lines[i] = "log-error=" + errLog
				seen["log-error"] = true
			}
		} else if section == "client" && key == "port" {
			lines[i] = fmt.Sprintf("port=%d", port)
		}
	}

	// Ensure any missing managed keys are present under [mysqld].
	var missing []string
	if !seen["basedir"] {
		missing = append(missing, "basedir="+baseDir)
	}
	if !seen["datadir"] {
		missing = append(missing, "datadir="+dataDir)
	}
	if !seen["port"] {
		missing = append(missing, fmt.Sprintf("port=%d", port))
	}
	if !seen["pid-file"] {
		missing = append(missing, "pid-file="+pidFile)
	}
	if !seen["log-error"] {
		missing = append(missing, "log-error="+errLog)
	}
	if len(missing) > 0 {
		inserted := false
		for i, line := range lines {
			if strings.EqualFold(strings.TrimSpace(line), "[mysqld]") {
				head := append([]string{}, lines[:i+1]...)
				head = append(head, missing...)
				lines = append(head, lines[i+1:]...)
				inserted = true
				break
			}
		}
		if !inserted {
			lines = append(lines, "[mysqld]")
			lines = append(lines, missing...)
		}
	}

	return strings.Join(lines, "\n")
}
