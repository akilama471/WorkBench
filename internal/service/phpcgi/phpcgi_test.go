package phpcgi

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
}

func (m *mockProc) Start(cfg process.StartConfig) (*process.Process, error) {
	m.running = true
	return &process.Process{PID: 4444, Status: process.StatusRunning}, nil
}
func (m *mockProc) Stop(pid int) error                          { m.running = false; return nil }
func (m *mockProc) StopTree(pid int) error                      { return m.Stop(pid) }
func (m *mockProc) IsRunning(pid int) bool                      { return m.running }
func (m *mockProc) Run(cfg process.StartConfig) ([]byte, error) { return nil, nil }

func TestEnsureINICreatedAndRewrittenPerVersion(t *testing.T) {
	dir := t.TempDir()
	paths := filesystem.NewPaths(dir)
	for _, ver := range []string{"8.2.20", "8.3.30"} {
		verDir := filepath.Join(paths.Bin(), "php", ver)
		if err := os.MkdirAll(verDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(verDir, "php-cgi.exe"), []byte(""), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.MkdirAll(paths.Active(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ActivePHP()+".txt", []byte(filepath.Join(paths.Bin(), "php", "8.2.20")), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService(paths, &mockProc{}, logger.New(logger.LevelDebug, nil),
		service.WithPortChecker(fakePorts{}),
		service.WithProbe(nil),
		service.WithReadyTimeout(50*time.Millisecond),
	)
	if err := svc.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	ini82, err := os.ReadFile(filepath.Join(paths.Bin(), "php", "8.2.20", "php.ini"))
	if err != nil {
		t.Fatalf("expected php.ini in 8.2.20: %v", err)
	}
	wantExt := filepath.ToSlash(filepath.Join(paths.Bin(), "php", "8.2.20", "ext"))
	if !strings.Contains(string(ini82), wantExt) || !strings.Contains(string(ini82), "cgi.fix_pathinfo = 1") {
		t.Errorf("unexpected php.ini contents:\n%s", string(ini82))
	}
}
