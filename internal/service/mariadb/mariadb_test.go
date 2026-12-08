package mariadb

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
	if svc.ID() != "mariadb" {
		t.Errorf("ID() = %q, want \"mariadb\"", svc.ID())
	}
	if svc.Name() != "MariaDB" {
		t.Errorf("Name() = %q, want \"MariaDB\"", svc.Name())
	}
}

func TestServiceNotInstalled(t *testing.T) {
	svc := newTestService(t.TempDir(), &mockProcessManager{})
	if svc.IsInstalled() {
		t.Error("IsInstalled() should return false when no MariaDB directory exists")
	}
}

func TestServiceInstalled(t *testing.T) {
	dir := t.TempDir()
	mariadbBin := filepath.Join(dir, "bin", "mariadb", "11.4")
	if err := os.MkdirAll(mariadbBin, 0o755); err != nil {
		t.Fatal(err)
	}

	svc := newTestService(dir, &mockProcessManager{})
	if !svc.IsInstalled() {
		t.Error("IsInstalled() should return true when MariaDB directory exists")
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
		t.Fatal("expected error starting MariaDB when not installed")
	}
	if !errors.Is(err, service.ErrServiceNotInstalled) {
		t.Errorf("expected ErrServiceNotInstalled, got %v", err)
	}
}

func TestStartAlreadyRunning(t *testing.T) {
	dir := t.TempDir()
	mariadbBin := filepath.Join(dir, "bin", "mariadb", "11.4")
	mysqld := filepath.Join(mariadbBin, "mysqld.exe")
	_ = os.MkdirAll(filepath.Join(mariadbBin, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(mariadbBin, "bin", "mariadb-install-db.exe"), []byte(""), 0o755)
	if err := os.MkdirAll(mariadbBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mysqld, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}

	proc := &mockProcessManager{running: true}
	svc := newTestService(dir, proc)

	if err := svc.Start(); err != nil {
		t.Fatalf("first Start() failed: %v", err)
	}

	err := svc.Start()
	if err == nil {
		t.Fatal("expected error starting MariaDB when already running")
	}
	if !errors.Is(err, service.ErrServiceAlreadyRunning) {
		t.Errorf("expected ErrServiceAlreadyRunning, got %v", err)
	}
}

func TestStopNotRunning(t *testing.T) {
	svc := newTestService(t.TempDir(), &mockProcessManager{})
	if err := svc.Stop(); err != nil {
		t.Fatalf("expected idempotent Stop() to return nil, got %v", err)
	}
}

func TestStartAndStop(t *testing.T) {
	dir := t.TempDir()
	mariadbBin := filepath.Join(dir, "bin", "mariadb", "11.4")
	mysqld := filepath.Join(mariadbBin, "mysqld.exe")
	_ = os.MkdirAll(filepath.Join(mariadbBin, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(mariadbBin, "bin", "mariadb-install-db.exe"), []byte(""), 0o755)
	if err := os.MkdirAll(mariadbBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mysqld, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}

	proc := &mockProcessManager{running: true}
	svc := newTestService(dir, proc)

	if err := svc.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}
	if svc.Status() != service.StatusRunning {
		t.Errorf("after Start, Status() = %v, want StatusRunning", svc.Status())
	}

	if err := svc.Stop(); err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}
	if svc.Status() != service.StatusStopped {
		t.Errorf("after Stop, Status() = %v, want StatusStopped", svc.Status())
	}
}

func TestRestart(t *testing.T) {
	dir := t.TempDir()
	mariadbBin := filepath.Join(dir, "bin", "mariadb", "11.4")
	mysqld := filepath.Join(mariadbBin, "mysqld.exe")
	_ = os.MkdirAll(filepath.Join(mariadbBin, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(mariadbBin, "bin", "mariadb-install-db.exe"), []byte(""), 0o755)
	if err := os.MkdirAll(mariadbBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mysqld, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}

	proc := &mockProcessManager{running: true}
	svc := newTestService(dir, proc)

	if err := svc.Restart(); err != nil {
		t.Fatalf("Restart() failed: %v", err)
	}
	if svc.Status() != service.StatusRunning {
		t.Errorf("after Restart, Status() = %v, want StatusRunning", svc.Status())
	}
}

func TestDataDirectoryResolution(t *testing.T) {
	dir := t.TempDir()
	svc := newTestService(dir, &mockProcessManager{})
	expected := filepath.Join(dir, "data", "mariadb")
	if svc.DataDirectory() != expected {
		t.Errorf("DataDirectory() = %q, want %q", svc.DataDirectory(), expected)
	}
}

func TestDataDirectoryCreatedOnStart(t *testing.T) {
	dir := t.TempDir()
	mariadbBin := filepath.Join(dir, "bin", "mariadb", "11.4")
	mysqld := filepath.Join(mariadbBin, "mysqld.exe")
	_ = os.MkdirAll(filepath.Join(mariadbBin, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(mariadbBin, "bin", "mariadb-install-db.exe"), []byte(""), 0o755)
	if err := os.MkdirAll(mariadbBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mysqld, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}

	proc := &mockProcessManager{running: true}
	svc := newTestService(dir, proc)

	if err := svc.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	dataDir := svc.DataDirectory()
	info, err := os.Stat(dataDir)
	if err != nil {
		t.Fatalf("data directory not created: %v", err)
	}
	if !info.IsDir() {
		t.Error("data path is not a directory")
	}
}

func TestLogPaths(t *testing.T) {
	svc := newTestService(t.TempDir(), &mockProcessManager{})
	if svc.ErrorLogPath() == "" {
		t.Error("ErrorLogPath() should not be empty")
	}
}

func TestStatusDetectsProcessDeath(t *testing.T) {
	dir := t.TempDir()
	mariadbBin := filepath.Join(dir, "bin", "mariadb", "11.4")
	mysqld := filepath.Join(mariadbBin, "mysqld.exe")
	_ = os.MkdirAll(filepath.Join(mariadbBin, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(mariadbBin, "bin", "mariadb-install-db.exe"), []byte(""), 0o755)
	if err := os.MkdirAll(mariadbBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mysqld, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}

	proc := &mockProcessManager{running: true}
	svc := newTestService(dir, proc)

	if err := svc.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	proc.running = false

	if svc.Status() != service.StatusError {
		t.Errorf("Status() = %v, want StatusError after process death", svc.Status())
	}
}

func TestEnsureConfigCreatesAndRewritesOnVersionSwitch(t *testing.T) {
	dir := t.TempDir()
	for _, ver := range []string{"11.4.2", "11.7.2"} {
		verDir := filepath.Join(dir, "bin", "mariadb", ver, "bin")
		if err := os.MkdirAll(verDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(verDir, "mariadbd.exe"), []byte(""), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(verDir, "mariadb-install-db.exe"), []byte(""), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.MkdirAll(filepath.Join(dir, "active"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "active", "mariadb"), []byte("11.4.2"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := newTestService(dir, &mockProcessManager{running: true})
	if err := svc.Start(); err != nil {
		t.Fatalf("first Start() failed: %v", err)
	}

	iniPath := filepath.Join(dir, "etc", "mariadb", "my.ini")
	raw, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatalf("expected my.ini to be created: %v", err)
	}
	want114 := "basedir=" + filepath.ToSlash(filepath.Join(dir, "bin", "mariadb", "11.4.2"))
	if !strings.Contains(string(raw), want114) {
		t.Fatalf("expected %q in my.ini, got:\n%s", want114, string(raw))
	}

	// Add a custom user setting and switch active version to 11.7.2.
	if err := os.WriteFile(iniPath, append(raw, []byte("\nmax_allowed_packet=64M\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := svc.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "active", "mariadb"), []byte("11.7.2"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := svc.Start(); err != nil {
		t.Fatalf("second Start() failed: %v", err)
	}

	updated, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	want117 := "basedir=" + filepath.ToSlash(filepath.Join(dir, "bin", "mariadb", "11.7.2"))
	if !strings.Contains(string(updated), want117) {
		t.Errorf("expected %q after version switch, got:\n%s", want117, string(updated))
	}
	if !strings.Contains(string(updated), "max_allowed_packet=64M") {
		t.Errorf("custom user setting lost after rewrite:\n%s", string(updated))
	}
}
