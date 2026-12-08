package service

import (
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/process"
)

// Kind groups services by role in the development stack.
type Kind string

const (
	KindWebServer   Kind = "web"
	KindDatabase    Kind = "database"
	KindMail        Kind = "mail"
	KindRuntimePool Kind = "runtime_pool"
	KindTool        Kind = "tool"
)

// PortSpec describes a network port used by a service.
type PortSpec struct {
	Name string
	Port int
	SSL  bool
}

// Installation describes the resolved on-disk binaries and paths for a service.
type Installation struct {
	BinDir     string
	Executable string
	ConfigPath string
	DataDir    string
	Version    string
}

// LogSource identifies a log file produced by a service.
type LogSource struct {
	Name string
	Path string
}

// Env provides shared runtime dependencies to a Definition.
type Env struct {
	Paths   *filesystem.Paths
	Process process.Manager
	Log     *logger.Logger
	// Ports overrides default ports by PortSpec.Name (e.g. "http", "https", "tcp").
	Ports map[string]int
}

// Port returns the configured port for name, or fallback if unconfigured.
func (e *Env) Port(name string, fallback int) int {
	if e != nil && e.Ports != nil {
		if p, ok := e.Ports[name]; ok && p > 0 {
			return p
		}
	}
	return fallback
}

// Definition declares everything needed to supervise a specific service.
type Definition interface {
	ID() string
	Name() string
	Kind() Kind
	Ports(env *Env) []PortSpec
	Dependencies() []string
	Conflicts() []string

	Resolve(env *Env) (*Installation, error)
	Prepare(env *Env, inst *Installation) error
	Validate(env *Env, inst *Installation) error
	Command(env *Env, inst *Installation) process.StartConfig
	Shutdown(env *Env, inst *Installation, pid int) error
	Probe(env *Env, inst *Installation) HealthProbe
	PIDFile(env *Env, inst *Installation) string
	Logs(env *Env) []LogSource
}

// Reloader is optionally implemented by definitions that support graceful config reload.
type Reloader interface {
	Reload(env *Env, inst *Installation) error
}
