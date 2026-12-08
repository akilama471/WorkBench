package nginx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/network"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/internal/service"
)

type fakePorts struct{}

func (fakePorts) IsFree(int) bool                     { return true }
func (fakePorts) Owner(int) (network.OwnerInfo, bool) { return network.OwnerInfo{}, false }
func (fakePorts) FindFree(p int) (int, error)         { return p, nil }

type mockProc struct {
	running bool
	started bool
	ran     [][]string
}

func (m *mockProc) Start(cfg process.StartConfig) (*process.Process, error) {
	m.started = true
	m.running = true
	return &process.Process{PID: 3333, Status: process.StatusRunning}, nil
}
func (m *mockProc) Stop(pid int) error     { m.running = false; return nil }
func (m *mockProc) StopTree(pid int) error { return m.Stop(pid) }
func (m *mockProc) IsRunning(pid int) bool { return m.running }
func (m *mockProc) Run(cfg process.StartConfig) ([]byte, error) {
	m.ran = append(m.ran, cfg.Args)
	for _, a := range cfg.Args {
		if a == "quit" {
			m.running = false
		}
	}
	return nil, nil
}

func TestNginxStartConfiguresAndStops(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin", "nginx", "1.27.3")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "nginx.exe"), []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}

	pm := &mockProc{}
	svc := NewService(filesystem.NewPaths(dir), pm, logger.New(logger.LevelDebug, nil),
		service.WithPortChecker(fakePorts{}),
		service.WithProbe(nil),
		service.WithReadyTimeout(50*time.Millisecond),
	)
	svc.SetPorts(8080, 0)

	if err := svc.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	confBytes, err := os.ReadFile(filepath.Join(dir, "etc", "nginx", "nginx.conf"))
	if err != nil {
		t.Fatalf("expected nginx.conf to be generated: %v", err)
	}
	if !strings.Contains(string(confBytes), "listen       8080;") {
		t.Errorf("nginx.conf missing listen 8080:\n%s", string(confBytes))
	}

	if err := svc.Stop(); err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}
	if svc.Status() != service.StatusStopped {
		t.Errorf("Status() = %v, want Stopped", svc.Status())
	}
}
