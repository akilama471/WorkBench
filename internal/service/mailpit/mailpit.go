package mailpit

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/internal/service"
	"github.com/akilama471/WorkBench/internal/service/common"
)

const (
	defaultSMTPPort = 1025
	defaultHTTPPort = 8025
)

// Service supervises Mailpit using the shared service.Supervisor.
type Service struct {
	*service.Supervisor
	env *service.Env
	def *Definition
}

// NewService creates a supervised Mailpit service.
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

// IsInstalled reports whether a Mailpit binary directory exists.
func (s *Service) IsInstalled() bool {
	binDir, _ := s.def.resolveBinDir(s.env)
	info, err := os.Stat(binDir)
	return err == nil && info.IsDir()
}

// WebURL returns Mailpit's local web UI URL.
func (s *Service) WebURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", s.env.Port("http", defaultHTTPPort))
}

// Definition declares Mailpit's lifecycle for service.Supervisor.
type Definition struct{}

func (d *Definition) ID() string   { return "mailpit" }
func (d *Definition) Name() string { return "Mailpit" }
func (d *Definition) Kind() service.Kind {
	return service.KindMail
}

func (d *Definition) Ports(env *service.Env) []service.PortSpec {
	return []service.PortSpec{
		{Name: "http", Port: env.Port("http", defaultHTTPPort)},
		{Name: "smtp", Port: env.Port("smtp", defaultSMTPPort)},
	}
}

func (d *Definition) Dependencies() []string { return nil }
func (d *Definition) Conflicts() []string    { return nil }

func (d *Definition) resolveBinDir(env *service.Env) (string, string) {
	return common.ResolveActiveOrLatestBinDir(
		filepath.Join(env.Paths.Bin(), "mailpit"),
		filepath.Join(env.Paths.Active(), "mailpit"),
		"mailpit.exe",
		"mailpit",
	)
}

func (d *Definition) Resolve(env *service.Env) (*service.Installation, error) {
	binDir, ver := d.resolveBinDir(env)
	if info, err := os.Stat(binDir); err != nil || !info.IsDir() {
		return nil, service.ErrServiceNotInstalled
	}
	exe := common.ResolveExecutable(binDir, "mailpit.exe", "mailpit")
	if exe == "" {
		return nil, fmt.Errorf("mailpit executable not found in %s", binDir)
	}
	return &service.Installation{
		BinDir:     binDir,
		Executable: exe,
		DataDir:    env.Paths.MailpitData(),
		Version:    ver,
	}, nil
}

func (d *Definition) Prepare(env *service.Env, inst *service.Installation) error {
	if err := os.MkdirAll(env.Paths.MailpitData(), 0o755); err != nil {
		return err
	}
	return os.MkdirAll(env.Paths.MailpitLogs(), 0o755)
}

func (d *Definition) Validate(env *service.Env, inst *service.Installation) error {
	return nil
}

func (d *Definition) Command(env *service.Env, inst *service.Installation) process.StartConfig {
	smtpPort := env.Port("smtp", defaultSMTPPort)
	httpPort := env.Port("http", defaultHTTPPort)
	dbPath := filepath.Join(env.Paths.MailpitData(), "mailpit.db")
	return process.StartConfig{
		Executable: inst.Executable,
		Args: []string{
			"--smtp", fmt.Sprintf("127.0.0.1:%d", smtpPort),
			"--listen", fmt.Sprintf("127.0.0.1:%d", httpPort),
			"--database", dbPath,
		},
		Directory: inst.BinDir,
	}
}

func (d *Definition) Shutdown(env *service.Env, inst *service.Installation, pid int) error {
	return env.Process.StopTree(pid)
}

func (d *Definition) Probe(env *service.Env, inst *service.Installation) service.HealthProbe {
	httpPort := env.Port("http", defaultHTTPPort)
	return service.HTTPProbe{
		URL: fmt.Sprintf("http://127.0.0.1:%d/livez", httpPort),
	}
}

func (d *Definition) PIDFile(env *service.Env, inst *service.Installation) string {
	return ""
}

func (d *Definition) Logs(env *service.Env) []service.LogSource {
	return []service.LogSource{
		{Name: "Output Log", Path: filepath.Join(env.Paths.Logs(), "mailpit", "mailpit.out.log")},
	}
}
