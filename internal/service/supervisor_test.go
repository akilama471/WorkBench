package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/network"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/pkg/events"
)

type fakeProcessMgr struct {
	mu          sync.Mutex
	running     map[int]bool
	doneChs     map[int]chan struct{}
	nextPID     int
	startHook   func(cfg process.StartConfig, proc *process.Process)
	stopTreeLog []int
	shutdownOK  bool
}

func newFakeProcessMgr() *fakeProcessMgr {
	return &fakeProcessMgr{
		running: make(map[int]bool),
		doneChs: make(map[int]chan struct{}),
		nextPID: 1000,
	}
}

func (f *fakeProcessMgr) Start(cfg process.StartConfig) (*process.Process, error) {
	f.mu.Lock()
	f.nextPID++
	pid := f.nextPID
	f.running[pid] = true
	done := make(chan struct{})
	f.doneChs[pid] = done
	f.mu.Unlock()

	proc := &process.Process{
		PID:        pid,
		Executable: cfg.Executable,
		Status:     process.StatusRunning,
		Done:       done,
	}
	if f.startHook != nil {
		go f.startHook(cfg, proc)
	}
	return proc, nil
}

func (f *fakeProcessMgr) Stop(pid int) error {
	f.mu.Lock()
	delete(f.running, pid)
	if ch, ok := f.doneChs[pid]; ok {
		delete(f.doneChs, pid)
		close(ch)
	}
	f.mu.Unlock()
	return nil
}

func (f *fakeProcessMgr) StopTree(pid int) error {
	f.mu.Lock()
	f.stopTreeLog = append(f.stopTreeLog, pid)
	delete(f.running, pid)
	f.mu.Unlock()
	return nil
}

func (f *fakeProcessMgr) IsRunning(pid int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running[pid]
}

func (f *fakeProcessMgr) Run(cfg process.StartConfig) ([]byte, error) {
	return nil, nil
}

type fakePorts struct {
	busy map[int]network.OwnerInfo
	free bool
}

func (p *fakePorts) IsFree(port int) bool {
	if p.busy != nil {
		if _, ok := p.busy[port]; ok {
			return false
		}
	}
	return p.free
}

func (p *fakePorts) Owner(port int) (network.OwnerInfo, bool) {
	if p.busy == nil {
		return network.OwnerInfo{}, false
	}
	o, ok := p.busy[port]
	return o, ok
}

func (p *fakePorts) FindFree(start int) (int, error) {
	return start, nil
}

type fakeProbe struct {
	err error
}

func (p *fakeProbe) Check(ctx context.Context) error { return p.err }

type fakeDef struct {
	id          string
	port        int
	installed   bool
	prepareErr  error
	validateErr error
	shutdownErr error
	probe       HealthProbe
	onShutdown  func(pid int)
}

func (d *fakeDef) ID() string             { return d.id }
func (d *fakeDef) Name() string           { return d.id }
func (d *fakeDef) Kind() Kind             { return KindWebServer }
func (d *fakeDef) Ports(*Env) []PortSpec  { return []PortSpec{{Name: "http", Port: d.port}} }
func (d *fakeDef) Dependencies() []string { return nil }
func (d *fakeDef) Conflicts() []string    { return nil }
func (d *fakeDef) Resolve(*Env) (*Installation, error) {
	if !d.installed {
		return nil, ErrServiceNotInstalled
	}
	return &Installation{BinDir: "/bin", Executable: "/bin/app", Version: "1.0"}, nil
}
func (d *fakeDef) Prepare(*Env, *Installation) error  { return d.prepareErr }
func (d *fakeDef) Validate(*Env, *Installation) error { return d.validateErr }
func (d *fakeDef) Command(*Env, *Installation) process.StartConfig {
	return process.StartConfig{Executable: "/bin/app"}
}
func (d *fakeDef) Shutdown(_ *Env, _ *Installation, pid int) error {
	if d.onShutdown != nil {
		d.onShutdown(pid)
	}
	return d.shutdownErr
}
func (d *fakeDef) Probe(*Env, *Installation) HealthProbe { return d.probe }
func (d *fakeDef) PIDFile(*Env, *Installation) string    { return "" }
func (d *fakeDef) Logs(*Env) []LogSource                 { return nil }

func TestSupervisorStartStopAndEvents(t *testing.T) {
	dir := t.TempDir()
	pm := newFakeProcessMgr()
	bus := events.NewBus()
	var statuses []string
	var mu sync.Mutex
	bus.Subscribe(events.ServiceStatusChanged, func(ev events.Event) {
		mu.Lock()
		defer mu.Unlock()
		if m, ok := ev.Payload.(map[string]any); ok {
			statuses = append(statuses, m["status"].(string))
		}
	})

	def := &fakeDef{
		id:        "nginx",
		port:      8080,
		installed: true,
		probe:     &fakeProbe{},
		onShutdown: func(pid int) {
			_ = pm.Stop(pid)
		},
	}
	env := &Env{Paths: filesystem.NewPaths(dir), Process: pm}
	sup := NewSupervisor(def, env,
		WithPortChecker(&fakePorts{free: true}),
		WithEventBus(bus),
		WithReadyTimeout(500*time.Millisecond),
	)

	if err := sup.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}
	if sup.Status() != StatusRunning {
		t.Fatalf("Status() = %v, want Running", sup.Status())
	}
	if err := sup.Stop(); err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}
	if sup.Status() != StatusStopped {
		t.Fatalf("Status() = %v, want Stopped", sup.Status())
	}

	mu.Lock()
	got := strings.Join(statuses, ",")
	mu.Unlock()
	if got != "Starting,Running,Stopping,Stopped" {
		t.Errorf("status transitions = %q, want Starting,Running,Stopping,Stopped", got)
	}
}

func TestSupervisorPortBusyIncludesOwner(t *testing.T) {
	pm := newFakeProcessMgr()
	def := &fakeDef{id: "apache", port: 80, installed: true}
	sup := NewSupervisor(def, &Env{Process: pm},
		WithPortChecker(&fakePorts{
			free: false,
			busy: map[int]network.OwnerInfo{80: {PID: 4, Name: "System"}},
		}),
	)

	err := sup.Start()
	if err == nil {
		t.Fatal("expected error when port 80 is busy")
	}
	if !strings.Contains(err.Error(), "System") || !strings.Contains(err.Error(), "4") {
		t.Errorf("error %q should include owner name and pid", err.Error())
	}
	if sup.Status() != StatusError {
		t.Errorf("Status() = %v, want Error", sup.Status())
	}
}

func TestSupervisorEarlyExitIncludesLogTail(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "logs", "apache", "apache.out.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("AH00526: Syntax error on line 12\n"), 0644); err != nil {
		t.Fatal(err)
	}

	pm := newFakeProcessMgr()
	pm.startHook = func(cfg process.StartConfig, proc *process.Process) {
		time.Sleep(15 * time.Millisecond)
		_ = pm.Stop(proc.PID)
	}

	def := &fakeDef{
		id:        "apache",
		port:      80,
		installed: true,
		probe:     &fakeProbe{err: errors.New("connection refused")},
	}
	sup := NewSupervisor(def, &Env{Paths: filesystem.NewPaths(dir), Process: pm},
		WithPortChecker(&fakePorts{free: true}),
		WithReadyTimeout(500*time.Millisecond),
	)

	err := sup.Start()
	if err == nil {
		t.Fatal("expected error on early exit")
	}
	if !strings.Contains(err.Error(), "AH00526") {
		t.Errorf("expected log tail in error, got: %v", err)
	}
	if sup.Status() != StatusError {
		t.Errorf("Status() = %v, want Error", sup.Status())
	}
}

func TestSupervisorProbeTimeoutKillsTree(t *testing.T) {
	pm := newFakeProcessMgr()
	def := &fakeDef{
		id:        "mariadb",
		port:      3306,
		installed: true,
		probe:     &fakeProbe{err: errors.New("dial refused")},
	}
	sup := NewSupervisor(def, &Env{Process: pm},
		WithPortChecker(&fakePorts{free: true}),
		WithReadyTimeout(80*time.Millisecond),
	)

	err := sup.Start()
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if len(pm.stopTreeLog) == 0 {
		t.Error("expected StopTree to be called after probe timeout")
	}
	if sup.Status() != StatusError {
		t.Errorf("Status() = %v, want Error", sup.Status())
	}
}

func TestSupervisorDetectsUnexpectedProcessDeath(t *testing.T) {
	pm := newFakeProcessMgr()
	def := &fakeDef{id: "mysql", port: 3306, installed: true, probe: &fakeProbe{}}
	sup := NewSupervisor(def, &Env{Process: pm},
		WithPortChecker(&fakePorts{free: true}),
		WithReadyTimeout(200*time.Millisecond),
	)

	if err := sup.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}
	_ = pm.Stop(sup.PID())

	if got := sup.Status(); got != StatusError {
		t.Errorf("Status() = %v, want Error after unexpected death", got)
	}
}
