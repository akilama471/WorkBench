package core

import (
	"testing"
	"time"

	"github.com/akilama471/WorkBench/internal/network"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/internal/service"
)

type stubPorts struct{}

func (stubPorts) IsFree(int) bool                     { return true }
func (stubPorts) Owner(int) (network.OwnerInfo, bool) { return network.OwnerInfo{}, false }
func (stubPorts) FindFree(p int) (int, error)         { return p, nil }

type stubProc struct {
	running map[int]bool
	nextPID int
}

func (s *stubProc) Start(cfg process.StartConfig) (*process.Process, error) {
	s.nextPID++
	s.running[s.nextPID] = true
	return &process.Process{PID: s.nextPID, Status: process.StatusRunning}, nil
}
func (s *stubProc) Stop(pid int) error     { delete(s.running, pid); return nil }
func (s *stubProc) StopTree(pid int) error { delete(s.running, pid); return nil }
func (s *stubProc) IsRunning(pid int) bool { return s.running[pid] }
func (s *stubProc) Run(cfg process.StartConfig) ([]byte, error) {
	return nil, nil
}

type stubDef struct {
	id        string
	kind      service.Kind
	ports     []service.PortSpec
	deps      []string
	conflicts []string
}

func (d *stubDef) ID() string                            { return d.id }
func (d *stubDef) Name() string                          { return d.id }
func (d *stubDef) Kind() service.Kind                    { return d.kind }
func (d *stubDef) Ports(*service.Env) []service.PortSpec { return d.ports }
func (d *stubDef) Dependencies() []string                { return d.deps }
func (d *stubDef) Conflicts() []string                   { return d.conflicts }
func (d *stubDef) Resolve(*service.Env) (*service.Installation, error) {
	return &service.Installation{Executable: "/bin/app"}, nil
}
func (d *stubDef) Prepare(*service.Env, *service.Installation) error  { return nil }
func (d *stubDef) Validate(*service.Env, *service.Installation) error { return nil }
func (d *stubDef) Command(*service.Env, *service.Installation) process.StartConfig {
	return process.StartConfig{}
}
func (d *stubDef) Shutdown(*service.Env, *service.Installation, int) error       { return nil }
func (d *stubDef) Probe(*service.Env, *service.Installation) service.HealthProbe { return nil }
func (d *stubDef) PIDFile(*service.Env, *service.Installation) string            { return "" }
func (d *stubDef) Logs(*service.Env) []service.LogSource                         { return nil }

func newStubSup(def *stubDef, proc *stubProc) *service.Supervisor {
	return service.NewSupervisor(def, &service.Env{Process: proc},
		service.WithPortChecker(stubPorts{}),
		service.WithReadyTimeout(50*time.Millisecond),
	)
}

func TestOrchestratorStartsDependencies(t *testing.T) {
	proc := &stubProc{running: make(map[int]bool)}
	mgr := service.NewManager()
	_ = mgr.Register(newStubSup(&stubDef{id: "php-cgi", kind: service.KindRuntimePool, ports: []service.PortSpec{{Name: "fcgi", Port: 9000}}}, proc))
	_ = mgr.Register(newStubSup(&stubDef{id: "apache", kind: service.KindWebServer, ports: []service.PortSpec{{Name: "http", Port: 80}}, deps: []string{"php-cgi"}}, proc))

	orch := NewOrchestrator(mgr, nil)
	if err := orch.Start("apache"); err != nil {
		t.Fatalf("Start(apache) failed: %v", err)
	}
	if st, _ := mgr.Status("php-cgi"); st != service.StatusRunning {
		t.Errorf("php-cgi status = %v, want Running", st)
	}
	if st, _ := mgr.Status("apache"); st != service.StatusRunning {
		t.Errorf("apache status = %v, want Running", st)
	}
}

func TestOrchestratorRejectsWebServersOnSamePort(t *testing.T) {
	proc := &stubProc{running: make(map[int]bool)}
	mgr := service.NewManager()
	_ = mgr.Register(newStubSup(&stubDef{
		id:    "apache",
		kind:  service.KindWebServer,
		ports: []service.PortSpec{{Name: "http", Port: 80}, {Name: "https", Port: 443, SSL: true}},
	}, proc))
	_ = mgr.Register(newStubSup(&stubDef{
		id:    "nginx",
		kind:  service.KindWebServer,
		ports: []service.PortSpec{{Name: "http", Port: 80}, {Name: "https", Port: 8443, SSL: true}},
	}, proc))

	orch := NewOrchestrator(mgr, nil)
	if err := orch.Start("apache"); err != nil {
		t.Fatalf("Start(apache) failed: %v", err)
	}
	if err := orch.Start("nginx"); err == nil {
		t.Fatal("expected error when starting nginx on same HTTP port 80 as apache")
	}
}

func TestOrchestratorAllowsWebServersOnDifferentPorts(t *testing.T) {
	proc := &stubProc{running: make(map[int]bool)}
	mgr := service.NewManager()
	_ = mgr.Register(newStubSup(&stubDef{
		id:    "apache",
		kind:  service.KindWebServer,
		ports: []service.PortSpec{{Name: "http", Port: 80}, {Name: "https", Port: 443, SSL: true}},
	}, proc))
	_ = mgr.Register(newStubSup(&stubDef{
		id:    "nginx",
		kind:  service.KindWebServer,
		ports: []service.PortSpec{{Name: "http", Port: 8080}, {Name: "https", Port: 8443, SSL: true}},
	}, proc))

	orch := NewOrchestrator(mgr, nil)
	if err := orch.Start("apache"); err != nil {
		t.Fatalf("Start(apache) failed: %v", err)
	}
	if err := orch.Start("nginx"); err != nil {
		t.Fatalf("Start(nginx) on different ports failed: %v", err)
	}
}
