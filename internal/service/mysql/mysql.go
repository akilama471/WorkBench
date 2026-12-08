package mysql

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/akilama471/WorkBench/internal/config"
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/internal/service"
	"github.com/akilama471/WorkBench/internal/service/common"
)

const defaultPort = 3306

// Service supervises MySQL using the shared service.Supervisor.
type Service struct {
	*service.Supervisor
	env *service.Env
	def *Definition
}

// NewService creates a supervised MySQL service.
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

// IsInstalled reports whether a MySQL binary directory exists.
func (s *Service) IsInstalled() bool {
	binDir, _ := s.def.resolveBinDir(s.env)
	info, err := os.Stat(binDir)
	return err == nil && info.IsDir()
}

// ErrorLogPath returns the MySQL error log file path.
func (s *Service) ErrorLogPath() string {
	return filepath.Join(s.env.Paths.MySQLLogs(), "error.log")
}

// DataDirectory returns the MySQL data directory path.
func (s *Service) DataDirectory() string {
	return s.env.Paths.MySQLData()
}

// SetPort configures the TCP port for MySQL.
func (s *Service) SetPort(port int) {
	if s.env.Ports == nil {
		s.env.Ports = make(map[string]int)
	}
	s.env.Ports["tcp"] = port
}

// Definition declares MySQL's lifecycle for service.Supervisor.
type Definition struct{}

func (d *Definition) ID() string   { return "mysql" }
func (d *Definition) Name() string { return "MySQL" }
func (d *Definition) Kind() service.Kind {
	return service.KindDatabase
}

func (d *Definition) Ports(env *service.Env) []service.PortSpec {
	return []service.PortSpec{{Name: "tcp", Port: env.Port("tcp", defaultPort)}}
}

func (d *Definition) Dependencies() []string { return nil }
func (d *Definition) Conflicts() []string    { return []string{"mariadb"} }

func (d *Definition) resolveBinDir(env *service.Env) (string, string) {
	return common.ResolveActiveOrLatestBinDir(
		filepath.Join(env.Paths.Bin(), "mysql"),
		filepath.Join(env.Paths.Active(), "mysql"),
		filepath.Join("bin", "mysqld.exe"),
		filepath.Join("bin", "mysqld"),
		"mysqld.exe",
		"mysqld",
	)
}

func (d *Definition) Resolve(env *service.Env) (*service.Installation, error) {
	binDir, ver := d.resolveBinDir(env)
	if info, err := os.Stat(binDir); err != nil || !info.IsDir() {
		return nil, service.ErrServiceNotInstalled
	}
	exe := common.ResolveExecutable(binDir,
		filepath.Join("bin", "mysqld.exe"),
		"mysqld.exe",
		filepath.Join("bin", "mysqld"),
		"mysqld",
	)
	if exe == "" {
		return nil, fmt.Errorf("MySQL mysqld executable not found in %s", binDir)
	}
	conf := common.ResolveExecutable(env.Paths.MySQLConfig(), "my.ini", "my.cnf")
	return &service.Installation{
		BinDir:     binDir,
		Executable: exe,
		ConfigPath: conf,
		DataDir:    env.Paths.MySQLData(),
		Version:    ver,
	}, nil
}

func (d *Definition) Prepare(env *service.Env, inst *service.Installation) error {
	if err := d.ensureConfig(env, inst); err != nil {
		return fmt.Errorf("prepare MySQL config: %w", err)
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
		env.Log.Info(logger.CategoryService, "initializing MySQL data directory", "dir", dataDir)
	}

	out, err := env.Process.Run(process.StartConfig{
		Executable: inst.Executable,
		Args:       []string{"--initialize-insecure", "--datadir=" + dataDir},
		Directory:  inst.BinDir,
		Timeout:    60 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("failed to initialize mysql data dir: %w (%s)", err, string(out))
	}
	return nil
}

func (d *Definition) Validate(env *service.Env, inst *service.Installation) error {
	return nil
}

func (d *Definition) Command(env *service.Env, inst *service.Installation) process.StartConfig {
	port := env.Port("tcp", defaultPort)
	var args []string
	// --defaults-file must be the very first argument for mysqld.
	if inst.ConfigPath != "" {
		args = append(args, "--defaults-file="+inst.ConfigPath)
	}
	args = append(args,
		"--datadir="+inst.DataDir,
		fmt.Sprintf("--port=%d", port),
		"--pid-file="+filepath.Join(inst.DataDir, "mysql.pid"),
		"--log-error="+filepath.Join(env.Paths.MySQLLogs(), "error.log"),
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
		filepath.Join("bin", "mysqladmin.exe"),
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
	return common.FindAnyPIDFile(env.Paths.MySQLData(), "mysql.pid")
}

func (d *Definition) Logs(env *service.Env) []service.LogSource {
	return []service.LogSource{
		{Name: "Error Log", Path: filepath.Join(env.Paths.MySQLLogs(), "error.log")},
	}
}

const defaultMySQLINITmpl = `# Managed by WorkBench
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
	etcDir := env.Paths.MySQLConfig()
	logsDir := env.Paths.MySQLLogs()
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
	pidFile := filepath.ToSlash(filepath.Join(inst.DataDir, "mysql.pid"))
	errLog := filepath.ToSlash(filepath.Join(logsDir, "error.log"))

	raw, err := os.ReadFile(confPath)
	if os.IsNotExist(err) {
		rendered, rErr := config.RenderTemplate("mysql-my.ini", defaultMySQLINITmpl, struct {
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
	updated := common.SyncMySQLStyleINI(content, baseDir, dataDir, pidFile, errLog, port)
	if updated != content {
		if wErr := config.NewManager().Save(confPath, []byte(updated)); wErr != nil {
			return wErr
		}
	}
	inst.ConfigPath = confPath
	return nil
}
