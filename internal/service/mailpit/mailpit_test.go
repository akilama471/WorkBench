package mailpit

import (
	"os"
	"path/filepath"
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
	stopped bool
}

func (m *mockProc) Start(cfg process.StartConfig) (*process.Process, error) {
	m.started = true
	m.running = true
	return &process.Process{PID: 2222, Status: process.StatusRunning}, nil
}
func (m *mockProc) Stop(pid int) error     { m.running = false; m.stopped = true; return nil }
func (m *mockProc) StopTree(pid int) error { return m.Stop(pid) }
func (m *mockProc) IsRunning(pid int) bool { return m.running }
func (m *mockProc) Run(cfg process.StartConfig) ([]byte, error) {
	return nil, nil
}

func TestMailpitStartAndStop(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin", "mailpit", "1.21.0")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "mailpit.exe"), []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}

	pm := &mockProc{}
	svc := NewService(filesystem.NewPaths(dir), pm, logger.New(logger.LevelDebug, nil),
		service.WithPortChecker(fakePorts{}),
		service.WithProbe(nil),
		service.WithReadyTimeout(50*time.Millisecond),
	)

	if svc.ID() != "mailpit" || svc.Name() != "Mailpit" {
		t.Fatalf("unexpected ID/Name: %s/%s", svc.ID(), svc.Name())
	}
	if !svc.IsInstalled() {
		t.Fatal("expected IsInstalled() true")
	}
	if err := svc.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}
	if svc.Status() != service.StatusRunning {
		t.Errorf("Status() = %v, want Running", svc.Status())
	}
	if err := svc.Stop(); err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}
	if svc.Status() != service.StatusStopped {
		t.Errorf("Status() = %v, want Stopped", svc.Status())
	}
}
