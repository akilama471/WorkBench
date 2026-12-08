package mysql

import (
	"errors"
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

type mockProcessManager struct {
	started  bool
	stopped  bool
	running  bool
	startErr error
	stopErr  error
}

func (m *mockProcessManager) Start(config process.StartConfig) (*process.Process, error) {
	if m.startErr != nil {
		return nil, m.startErr
	}
	m.started = true
	return &process.Process{
		PID:        12345,
		Executable: config.Executable,
		Status:     process.StatusRunning,
	}, nil
}

func (m *mockProcessManager) Stop(pid int) error {
	if m.stopErr != nil {
		return m.stopErr
	}
	m.stopped = true
	return nil
}

func (m *mockProcessManager) IsRunning(pid int) bool {
	return m.running
}

func (m *mockProcessManager) StopTree(pid int) error {
	return m.Stop(pid)
}

func (m *mockProcessManager) Run(config process.StartConfig) ([]byte, error) {
	return nil, nil
}

func newTestService(dir string, proc process.Manager) *Service {
	paths := filesystem.NewPaths(dir)
	log := logger.New(logger.LevelDebug, nil)
	return NewService(paths, proc, log,
		service.WithPortChecker(fakePorts{}),
		service.WithProbe(nil),
		service.WithReadyTimeout(50*time.Millisecond),
	)
}

func TestServiceIDAndName(t *testing.T) {
	svc := newTestService(t.TempDir(), &mockProcessManager{})
	if svc.ID() != "mysql" {
		t.Errorf("ID() = %q, want \"mysql\"", svc.ID())
	}
	if svc.Name() != "MySQL" {
		t.Errorf("Name() = %q, want \"MySQL\"", svc.Name())
	}
}

func TestServiceNotInstalled(t *testing.T) {
	svc := newTestService(t.TempDir(), &mockProcessManager{})
	if svc.IsInstalled() {
		t.Error("IsInstalled() should return false when no MySQL directory exists")
	}
}

func TestServiceInstalled(t *testing.T) {
	dir := t.TempDir()
	mysqlBin := filepath.Join(dir, "bin", "mysql", "8.0.36")
	if err := os.MkdirAll(mysqlBin, 0o755); err != nil {
		t.Fatal(err)
	}

	svc := newTestService(dir, &mockProcessManager{})
	if !svc.IsInstalled() {
		t.Error("IsInstalled() should return true when MySQL directory exists")
	}
}

func TestServiceStatusInitiallyUnknown(t *testing.T) {
	svc := newTestService(t.TempDir(), &mockProcessManager{})
	if svc.Status() != service.StatusStopped {
		t.Errorf("Status() = %v, want StatusStopped", svc.Status())
	}
}

func TestStartNotInstalled(t *testing.T) {
	svc := newTestService(t.TempDir(), &mockProcessManager{})
	err := svc.Start()
	if err == nil {
		t.Fatal("expected error starting MySQL when not installed")
	}
	if !errors.Is(err, service.ErrServiceNotInstalled) {
		t.Errorf("expected ErrServiceNotInstalled, got %v", err)
	}
}

func TestStartSuccess(t *testing.T) {
	dir := t.TempDir()
	mysqlBin := filepath.Join(dir, "bin", "mysql", "8.0.36")
	if err := os.MkdirAll(mysqlBin, 0o755); err != nil {
		t.Fatal(err)
	}

	executable := filepath.Join(mysqlBin, "mysqld.exe")
	if err := os.WriteFile(executable, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}

	mockProc := &mockProcessManager{running: true}
	svc := newTestService(dir, mockProc)

	if err := svc.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	if !mockProc.started {
		t.Error("process manager Start() was not called")
	}
	if svc.Status() != service.StatusRunning {
		t.Errorf("Status() = %v, want StatusRunning", svc.Status())
	}
}

func TestEnsureConfigCreatesAndRewritesOnVersionSwitch(t *testing.T) {
	dir := t.TempDir()
	for _, ver := range []string{"8.0.36", "8.4.0"} {
		verDir := filepath.Join(dir, "bin", "mysql", ver, "bin")
		if err := os.MkdirAll(verDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(verDir, "mysqld.exe"), []byte(""), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.MkdirAll(filepath.Join(dir, "active"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "active", "mysql"), []byte("8.0.36"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := newTestService(dir, &mockProcessManager{running: true})
	if err := svc.Start(); err != nil {
		t.Fatalf("first Start() failed: %v", err)
	}

	iniPath := filepath.Join(dir, "etc", "mysql", "my.ini")
	raw, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatalf("expected my.ini to be created: %v", err)
	}
	want80 := "basedir=" + filepath.ToSlash(filepath.Join(dir, "bin", "mysql", "8.0.36"))
	if !strings.Contains(string(raw), want80) {
		t.Fatalf("expected %q in my.ini, got:\n%s", want80, string(raw))
	}

	if err := os.WriteFile(iniPath, append(raw, []byte("\nmax_allowed_packet=64M\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := svc.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "active", "mysql"), []byte("8.4.0"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := svc.Start(); err != nil {
		t.Fatalf("second Start() failed: %v", err)
	}

	updated, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	want84 := "basedir=" + filepath.ToSlash(filepath.Join(dir, "bin", "mysql", "8.4.0"))
	if !strings.Contains(string(updated), want84) {
		t.Errorf("expected %q after version switch, got:\n%s", want84, string(updated))
	}
	if !strings.Contains(string(updated), "max_allowed_packet=64M") {
		t.Errorf("custom user setting lost after rewrite:\n%s", string(updated))
	}
}
