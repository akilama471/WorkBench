package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/network"
	"github.com/akilama471/WorkBench/internal/platform"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/pkg/events"
)

// Supervisor manages the full lifecycle of a Definition and implements Service.
type Supervisor struct {
	def           Definition
	env           *Env
	ports         network.Checker
	bus           *events.Bus
	timeout       time.Duration
	probeOverride *HealthProbe

	mu        sync.RWMutex
	status    Status
	pid       int
	lastErr   string
	startedAt time.Time
	proc      *process.Process
}

// SupervisorOption configures optional Supervisor behavior.
type SupervisorOption func(*Supervisor)

// WithPortChecker overrides the port checker (used in tests).
func WithPortChecker(c network.Checker) SupervisorOption {
	return func(s *Supervisor) { s.ports = c }
}

// WithEventBus attaches an event bus for status transition notifications.
func WithEventBus(b *events.Bus) SupervisorOption {
	return func(s *Supervisor) { s.bus = b }
}

// WithReadyTimeout sets the readiness probe timeout.
func WithReadyTimeout(d time.Duration) SupervisorOption {
	return func(s *Supervisor) { s.timeout = d }
}

// WithProbe overrides the definition's readiness probe (used in unit tests).
func WithProbe(p HealthProbe) SupervisorOption {
	return func(s *Supervisor) { s.probeOverride = &p }
}

// NewSupervisor wraps a Definition in a thread-safe lifecycle supervisor.
func NewSupervisor(def Definition, env *Env, opts ...SupervisorOption) *Supervisor {
	s := &Supervisor{
		def:     def,
		env:     env,
		ports:   network.NewChecker(),
		status:  StatusStopped,
		timeout: 15 * time.Second,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *Supervisor) ID() string        { return s.def.ID() }
func (s *Supervisor) Name() string      { return s.def.Name() }
func (s *Supervisor) Kind() Kind        { return s.def.Kind() }
func (s *Supervisor) Ports() []PortSpec { return s.def.Ports(s.env) }
func (s *Supervisor) Logs() []LogSource { return s.def.Logs(s.env) }
func (s *Supervisor) Definition() Definition {
	return s.def
}

func (s *Supervisor) Port() int {
	ps := s.def.Ports(s.env)
	if len(ps) == 0 {
		return 0
	}
	return ps[0].Port
}

func (s *Supervisor) PID() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pid
}

func (s *Supervisor) LastError() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastErr
}

func (s *Supervisor) StartedAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.startedAt
}

func (s *Supervisor) IsInstalled() bool {
	inst, err := s.def.Resolve(s.env)
	return err == nil && inst != nil && inst.Executable != ""
}

func (s *Supervisor) Start() error {
	s.mu.Lock()
	if s.status == StatusRunning && s.pid > 0 && s.env.Process.IsRunning(s.pid) {
		s.mu.Unlock()
		return ErrServiceAlreadyRunning
	}
	if s.status == StatusStarting {
		s.mu.Unlock()
		return fmt.Errorf("%s is already starting", s.def.Name())
	}

	inst, err := s.def.Resolve(s.env)
	if err != nil || inst == nil || inst.Executable == "" {
		s.mu.Unlock()
		return fmt.Errorf("%s: %w", s.def.Name(), ErrServiceNotInstalled)
	}

	// Check port availability before launching.
	for _, p := range s.def.Ports(s.env) {
		if p.Port <= 0 {
			continue
		}
		if !s.ports.IsFree(p.Port) {
			ownerMsg := ""
			if owner, ok := s.ports.Owner(p.Port); ok {
				if owner.Name != "" {
					ownerMsg = fmt.Sprintf(" (used by %s, pid %d)", owner.Name, owner.PID)
				} else {
					ownerMsg = fmt.Sprintf(" (used by pid %d)", owner.PID)
				}
			}
			msg := fmt.Sprintf("port %d is already in use%s", p.Port, ownerMsg)
			s.setStatusLocked(StatusError, msg)
			s.mu.Unlock()
			return fmt.Errorf("failed to start %s: %s", s.def.Name(), msg)
		}
	}

	s.setStatusLocked(StatusStarting, "")
	s.mu.Unlock()

	if err := s.def.Prepare(s.env, inst); err != nil {
		s.fail(fmt.Sprintf("prepare failed: %v", err))
		return fmt.Errorf("failed to start %s: %w", s.def.Name(), err)
	}

	if err := s.def.Validate(s.env, inst); err != nil {
		s.fail(fmt.Sprintf("config validation failed: %v", err))
		return fmt.Errorf("failed to start %s: %w", s.def.Name(), err)
	}

	cfg := s.def.Command(s.env, inst)
	if cfg.StdoutPath == "" && s.env.Paths != nil {
		cfg.StdoutPath = filepath.Join(s.env.Paths.Logs(), s.def.ID(), s.def.ID()+".out.log")
	}
	if cfg.StderrPath == "" {
		cfg.StderrPath = cfg.StdoutPath
	}

	proc, err := s.env.Process.Start(cfg)
	if err != nil {
		msg := err.Error()
		if issue := platform.VCRedistIssue(); issue != "" {
			msg = msg + "\n" + issue
		}
		s.fail(msg)
		return fmt.Errorf("failed to start %s: %s", s.def.Name(), msg)
	}

	s.mu.Lock()
	s.pid = proc.PID
	s.proc = proc
	s.mu.Unlock()

	probe := s.def.Probe(s.env, inst)
	if s.probeOverride != nil {
		probe = *s.probeOverride
	}
	if err := WaitReady(context.Background(), probe, proc.Done, s.timeout); err != nil {
		tail := readLogTail(cfg.StderrPath, 20)
		// Ensure we don't leave an unresponsive process behind.
		_ = s.env.Process.StopTree(proc.PID)
		msg := err.Error()
		if tail != "" {
			msg = fmt.Sprintf("%s\n%s", msg, tail)
		}
		if issue := platform.VCRedistIssue(); issue != "" {
			msg = msg + "\n" + issue
		}
		s.mu.Lock()
		s.pid = 0
		s.proc = nil
		s.setStatusLocked(StatusError, msg)
		s.mu.Unlock()
		return fmt.Errorf("failed to start %s: %s", s.def.Name(), msg)
	}

	s.mu.Lock()
	s.startedAt = time.Now()
	s.setStatusLocked(StatusRunning, "")
	s.mu.Unlock()

	if s.env.Log != nil {
		s.env.Log.Info(logger.CategoryService, s.def.Name()+" started", "pid", proc.PID)
	}
	return nil
}

func (s *Supervisor) Stop() error {
	s.mu.Lock()
	pid := s.pid
	if pid == 0 {
		inst, err := s.def.Resolve(s.env)
		if err == nil && inst != nil {
			pid = s.readPIDFile(s.def.PIDFile(s.env, inst))
		}
	}
	if pid == 0 || !s.env.Process.IsRunning(pid) {
		s.pid = 0
		s.proc = nil
		s.startedAt = time.Time{}
		s.setStatusLocked(StatusStopped, "")
		s.mu.Unlock()
		return nil
	}

	s.setStatusLocked(StatusStopping, "")
	proc := s.proc
	s.mu.Unlock()

	inst, _ := s.def.Resolve(s.env)
	gracefulErr := s.def.Shutdown(s.env, inst, pid)

	if gracefulErr == nil {
		if !s.waitForExit(pid, proc, 10*time.Second) {
			gracefulErr = fmt.Errorf("graceful shutdown timed out")
		}
	}

	if gracefulErr != nil && s.env.Process.IsRunning(pid) {
		if err := s.env.Process.StopTree(pid); err != nil {
			s.fail(err.Error())
			return fmt.Errorf("failed to stop %s: %w", s.def.Name(), err)
		}
	}

	s.mu.Lock()
	s.pid = 0
	s.proc = nil
	s.startedAt = time.Time{}
	s.setStatusLocked(StatusStopped, "")
	s.mu.Unlock()

	if s.env.Log != nil {
		s.env.Log.Info(logger.CategoryService, s.def.Name()+" stopped")
	}
	return nil
}

func (s *Supervisor) Restart() error {
	if s.Status() == StatusRunning {
		if err := s.Stop(); err != nil {
			return fmt.Errorf("failed to stop %s during restart: %w", s.def.Name(), err)
		}
	}
	return s.Start()
}

// ConfigTest validates the service configuration without starting or reloading.
func (s *Supervisor) ConfigTest() error {
	inst, err := s.def.Resolve(s.env)
	if err != nil {
		return err
	}
	if err := s.def.Prepare(s.env, inst); err != nil {
		return err
	}
	return s.def.Validate(s.env, inst)
}

// Reload applies configuration changes without a full restart if supported.
func (s *Supervisor) Reload() error {
	r, ok := s.def.(Reloader)
	if !ok {
		return s.Restart()
	}
	inst, err := s.def.Resolve(s.env)
	if err != nil {
		return err
	}
	if err := s.def.Validate(s.env, inst); err != nil {
		return err
	}
	return r.Reload(s.env, inst)
}

func (s *Supervisor) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.status == StatusRunning && s.pid > 0 {
		if !s.env.Process.IsRunning(s.pid) {
			s.pid = 0
			s.proc = nil
			s.startedAt = time.Time{}
			s.setStatusLocked(StatusError, "process exited unexpectedly")
		}
		return s.status
	}

	if s.pid == 0 && s.status == StatusStopped {
		if inst, err := s.def.Resolve(s.env); err == nil && inst != nil {
			if pid := s.readPIDFile(s.def.PIDFile(s.env, inst)); pid > 0 && s.env.Process.IsRunning(pid) {
				s.pid = pid
				s.setStatusLocked(StatusRunning, "")
			}
		}
	}
	return s.status
}

func (s *Supervisor) fail(msg string) {
	s.mu.Lock()
	s.setStatusLocked(StatusError, msg)
	s.mu.Unlock()
	if s.env.Log != nil {
		s.env.Log.Error(logger.CategoryService, s.def.Name()+" error", "error", msg)
	}
}

func (s *Supervisor) setStatusLocked(next Status, errMsg string) {
	prev := s.status
	s.status = next
	s.lastErr = errMsg
	if s.bus != nil && prev != next {
		s.bus.Publish(events.Event{
			Type: events.ServiceStatusChanged,
			Payload: map[string]any{
				"id":     s.def.ID(),
				"status": next.String(),
				"error":  errMsg,
			},
		})
	}
}

func (s *Supervisor) waitForExit(pid int, proc *process.Process, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	if proc != nil && proc.Done != nil {
		select {
		case <-proc.Done:
			return true
		case <-time.After(timeout):
			return !s.env.Process.IsRunning(pid)
		}
	}
	for time.Now().Before(deadline) {
		if !s.env.Process.IsRunning(pid) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func (s *Supervisor) readPIDFile(path string) int {
	if path == "" {
		return 0
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	var pid int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &pid); err != nil {
		return 0
	}
	return pid
}

func readLogTail(path string, maxLines int) string {
	if path == "" || maxLines <= 0 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
