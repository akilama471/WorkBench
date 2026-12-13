package phpcgi

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/internal/runtime/php"
	"github.com/akilama471/WorkBench/internal/service"
	"github.com/akilama471/WorkBench/internal/service/common"
)

const defaultPort = 9000

// Service supervises a PHP FastCGI (php-cgi) worker pool.
type Service struct {
	*service.Supervisor
	env *service.Env
	def *Definition
}

// NewService creates a supervised PHP FastCGI pool service.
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

// NewVersionedService creates a PHP FastCGI service pinned to a specific PHP version and port.
func NewVersionedService(paths *filesystem.Paths, proc process.Manager, log *logger.Logger, version string, port int, opts ...service.SupervisorOption) *Service {
	env := &service.Env{
		Paths:   paths,
		Process: proc,
		Log:     log,
		Ports:   map[string]int{"fcgi": port},
	}
	def := &Definition{Version: version}
	return &Service{
		Supervisor: service.NewSupervisor(def, env, opts...),
		env:        env,
		def:        def,
	}
}

// SetPort configures the FastCGI bind port.
func (s *Service) SetPort(port int) {
	if s.env.Ports == nil {
		s.env.Ports = make(map[string]int)
	}
	s.env.Ports["fcgi"] = port
}

// Definition declares PHP FastCGI's lifecycle for service.Supervisor.
type Definition struct {
	Version string
}

func (d *Definition) ID() string {
	if d.Version != "" {
		return "php-cgi-" + d.Version
	}
	return "php-cgi"
}
func (d *Definition) Name() string {
	if d.Version != "" {
		return "PHP FastCGI (" + d.Version + ")"
	}
	return "PHP FastCGI"
}
func (d *Definition) Kind() service.Kind {
	return service.KindRuntimePool
}

func (d *Definition) Ports(env *service.Env) []service.PortSpec {
	return []service.PortSpec{{Name: "fcgi", Port: env.Port("fcgi", defaultPort)}}
}

func (d *Definition) Dependencies() []string { return nil }
func (d *Definition) Conflicts() []string    { return nil }

func (d *Definition) Resolve(env *service.Env) (*service.Installation, error) {
	var binDir, ver string
	if d.Version != "" {
		binDir = filepath.Join(env.Paths.Bin(), "php", d.Version)
		ver = d.Version
	} else {
		active := env.Paths.ActivePHP()
		if info, err := os.Stat(active); err == nil && info.IsDir() {
			if target, err := filepath.EvalSymlinks(active); err == nil {
				binDir = target
			} else {
				binDir = active
			}
			ver = filepath.Base(binDir)
		} else if data, err := os.ReadFile(active + ".txt"); err == nil {
			cand := string(data)
			if info, err := os.Stat(cand); err == nil && info.IsDir() {
				binDir = cand
				ver = filepath.Base(binDir)
			}
		}
		if binDir == "" {
			binDir, ver = common.ResolveBinDir(filepath.Join(env.Paths.Bin(), "php"), "php-cgi.exe", "php-cgi", "php.exe", "php")
		}
	}
	if info, err := os.Stat(binDir); err != nil || !info.IsDir() {
		return nil, service.ErrServiceNotInstalled
	}

	exe := common.ResolveExecutable(binDir, "php-cgi.exe", "php-cgi")
	if exe == "" {
		return nil, fmt.Errorf("php-cgi executable not found in %s", binDir)
	}
	return &service.Installation{
		BinDir:     binDir,
		Executable: exe,
		ConfigPath: filepath.Join(binDir, "php.ini"),
		Version:    ver,
	}, nil
}

func (d *Definition) Prepare(env *service.Env, inst *service.Installation) error {
	if err := os.MkdirAll(env.Paths.PHPLogs(), 0o755); err != nil {
		return err
	}
	return php.EnsureINI(inst.BinDir, php.INIOptions{
		ErrorLog: filepath.Join(env.Paths.PHPLogs(), "php_errors.log"),
		SMTPHost: "127.0.0.1",
		SMTPPort: 1025,
	})
}

func (d *Definition) Validate(env *service.Env, inst *service.Installation) error {
	return nil
}

func (d *Definition) Command(env *service.Env, inst *service.Installation) process.StartConfig {
	port := env.Port("fcgi", defaultPort)
	procEnv := append(os.Environ(),
		"PHP_FCGI_CHILDREN=4",
		"PHP_FCGI_MAX_REQUESTS=1000",
	)
	args := []string{"-b", fmt.Sprintf("127.0.0.1:%d", port)}
	if _, err := os.Stat(inst.ConfigPath); err == nil {
		args = append(args, "-c", inst.ConfigPath)
	}
	return process.StartConfig{
		Executable:  inst.Executable,
		Args:        args,
		Directory:   inst.BinDir,
		Environment: procEnv,
	}
}

func (d *Definition) Shutdown(env *service.Env, inst *service.Installation, pid int) error {
	return env.Process.StopTree(pid)
}

func (d *Definition) Probe(env *service.Env, inst *service.Installation) service.HealthProbe {
	return service.TCPProbe{Host: "127.0.0.1", Port: env.Port("fcgi", defaultPort)}
}

func (d *Definition) PIDFile(env *service.Env, inst *service.Installation) string {
	return ""
}

func (d *Definition) Logs(env *service.Env) []service.LogSource {
	return []service.LogSource{
		{Name: "PHP Error Log", Path: filepath.Join(env.Paths.PHPLogs(), "php_errors.log")},
	}
}
