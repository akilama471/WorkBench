package apache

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
	for _, a := range config.Args {
		if a == "shutdown" {
			m.running = false
			m.stopped = true
		}
	}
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
	if svc.ID() != "apache" {
		t.Errorf("ID() = %q, want \"apache\"", svc.ID())
	}
	if svc.Name() != "Apache" {
		t.Errorf("Name() = %q, want \"Apache\"", svc.Name())
	}
}

func TestServiceNotInstalled(t *testing.T) {
	svc := newTestService(t.TempDir(), &mockProcessManager{})
	if svc.IsInstalled() {
		t.Error("IsInstalled() should return false when no Apache directory exists")
	}
}

func TestServiceInstalled(t *testing.T) {
	dir := t.TempDir()
	apacheBin := filepath.Join(dir, "bin", "apache", "2.4.57")
	if err := os.MkdirAll(apacheBin, 0o755); err != nil {
		t.Fatal(err)
	}

	svc := newTestService(dir, &mockProcessManager{})
	if !svc.IsInstalled() {
		t.Error("IsInstalled() should return true when Apache directory exists")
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
		t.Fatal("expected error starting Apache when not installed")
	}
	if !errors.Is(err, service.ErrServiceNotInstalled) {
		t.Errorf("expected ErrServiceNotInstalled, got %v", err)
	}
}

func TestStartAlreadyRunning(t *testing.T) {
	dir := t.TempDir()
	apacheBin := filepath.Join(dir, "bin", "apache", "2.4.57")
	httpd := filepath.Join(apacheBin, "httpd.exe")
	if err := os.MkdirAll(apacheBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(httpd, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}
	apacheConf := filepath.Join(dir, "etc", "apache", "httpd.conf")
	if err := os.MkdirAll(filepath.Dir(apacheConf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(apacheConf, []byte("Listen 80\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	proc := &mockProcessManager{running: true}
	svc := newTestService(dir, proc)

	if err := svc.Start(); err != nil {
		t.Fatalf("first Start() failed: %v", err)
	}

	err := svc.Start()
	if err == nil {
		t.Fatal("expected error starting Apache when already running")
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
	apacheBin := filepath.Join(dir, "bin", "apache", "2.4.57")
	httpd := filepath.Join(apacheBin, "httpd.exe")
	if err := os.MkdirAll(apacheBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(httpd, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}
	apacheConf := filepath.Join(dir, "etc", "apache", "httpd.conf")
	if err := os.MkdirAll(filepath.Dir(apacheConf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(apacheConf, []byte("Listen 80\n"), 0o644); err != nil {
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
	apacheBin := filepath.Join(dir, "bin", "apache", "2.4.57")
	httpd := filepath.Join(apacheBin, "httpd.exe")
	if err := os.MkdirAll(apacheBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(httpd, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}
	apacheConf := filepath.Join(dir, "etc", "apache", "httpd.conf")
	if err := os.MkdirAll(filepath.Dir(apacheConf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(apacheConf, []byte("Listen 80\n"), 0o644); err != nil {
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

func TestLogPaths(t *testing.T) {
	svc := newTestService(t.TempDir(), &mockProcessManager{})
	if svc.ErrorLogPath() == "" {
		t.Error("ErrorLogPath() should not be empty")
	}
	if svc.AccessLogPath() == "" {
		t.Error("AccessLogPath() should not be empty")
	}
}

func TestStatusDetectsProcessDeath(t *testing.T) {
	dir := t.TempDir()
	apacheBin := filepath.Join(dir, "bin", "apache", "2.4.57")
	httpd := filepath.Join(apacheBin, "httpd.exe")
	if err := os.MkdirAll(apacheBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(httpd, []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}
	apacheConf := filepath.Join(dir, "etc", "apache", "httpd.conf")
	if err := os.MkdirAll(filepath.Dir(apacheConf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(apacheConf, []byte("Listen 80\n"), 0o644); err != nil {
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

func TestEnsureConfigRewritesPathsWhenRootMoves(t *testing.T) {
	dir := t.TempDir()
	apacheBin := filepath.Join(dir, "bin", "apache", "2.4.63")
	if err := os.MkdirAll(filepath.Join(apacheBin, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(apacheBin, "bin", "httpd.exe"), []byte(""), 0o755); err != nil {
		t.Fatal(err)
	}

	// Simulate an existing httpd.conf copied from a different machine/path.
	etcApache := filepath.Join(dir, "etc", "apache")
	if err := os.MkdirAll(etcApache, 0o755); err != nil {
		t.Fatal(err)
	}
	staleConf := `Define SRVROOT "C:/OldPath/bin/apache/2.4.50"
ServerRoot "C:/OldPath/bin/apache/2.4.50"
Listen 80
DocumentRoot "C:/OldPath/www"
<Directory "C:/OldPath/www">
    AllowOverride All
</Directory>
ErrorLog "C:/OldPath/logs/apache/error.log"
CustomLog "C:/OldPath/logs/apache/access.log" common
IncludeOptional "C:/OldPath/etc/apache/sites-enabled/*.conf"
`
	confPath := filepath.Join(etcApache, "httpd.conf")
	if err := os.WriteFile(confPath, []byte(staleConf), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := newTestService(dir, &mockProcessManager{running: true})
	svc.SetPorts(8088, 0)
	if err := svc.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	gotBytes, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	wantRoot := filepath.ToSlash(apacheBin)
	wantWWW := filepath.ToSlash(filepath.Join(dir, "www"))

	if !strings.Contains(got, `Define SRVROOT "`+wantRoot+`"`) {
		t.Errorf("SRVROOT not rewritten, got:\n%s", got)
	}
	if !strings.Contains(got, `DocumentRoot "`+wantWWW+`"`) {
		t.Errorf("DocumentRoot not rewritten, got:\n%s", got)
	}
	if !strings.Contains(got, `<Directory "`+wantWWW+`">`) {
		t.Errorf("<Directory> not rewritten, got:\n%s", got)
	}
	if !strings.Contains(got, "Listen 8088") {
		t.Errorf("Listen port not updated to 8088, got:\n%s", got)
	}
	if strings.Contains(got, "C:/OldPath") {
		t.Errorf("stale C:/OldPath still present:\n%s", got)
	}
}

func TestSwitchApacheVersionRewritesConfig(t *testing.T) {
	dir := t.TempDir()
	for _, ver := range []string{"2.4.57", "2.4.68"} {
		bin := filepath.Join(dir, "bin", "apache", ver, "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, "httpd.exe"), []byte(""), 0o755); err != nil {
			t.Fatal(err)
		}
		confDir := filepath.Join(dir, "bin", "apache", ver, "conf")
		if err := os.MkdirAll(confDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(confDir, "httpd.conf"), []byte("Define SRVROOT \"c:/Apache24\"\nServerRoot \"c:/Apache24\"\nListen 80\nDocumentRoot \"c:/Apache24/htdocs\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.MkdirAll(filepath.Join(dir, "active"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "active", "apache"), []byte("2.4.57"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := newTestService(dir, &mockProcessManager{running: true})
	if err := svc.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	gotBytes, err := os.ReadFile(filepath.Join(dir, "etc", "apache", "httpd.conf"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	wantRoot := filepath.ToSlash(filepath.Join(dir, "bin", "apache", "2.4.57"))
	if !strings.Contains(got, `Define SRVROOT "`+wantRoot+`"`) {
		t.Errorf("expected SRVROOT %q when active/apache=2.4.57, got:\n%s", wantRoot, got)
	}
}
