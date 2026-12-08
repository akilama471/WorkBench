//go:build darwin

package process

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

type manager struct{}

func NewManager() Manager {
	return &manager{}
}

func (m *manager) Start(config StartConfig) (*Process, error) {
	if config.Executable == "" {
		return nil, fmt.Errorf("executable path is required")
	}

	stdout, stderr, closeLogs, err := openLogFiles(config.StdoutPath, config.StderrPath)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(config.Executable, config.Args...)
	cmd.Dir = config.Directory
	cmd.Env = config.Environment
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		closeLogs()
		return nil, fmt.Errorf("failed to start process %s: %w", config.Executable, err)
	}

	done := make(chan struct{})
	proc := &Process{
		PID:        cmd.Process.Pid,
		Executable: config.Executable,
		Status:     StatusRunning,
		Done:       done,
	}

	go func() {
		defer close(done)
		defer closeLogs()
		err := cmd.Wait()
		proc.ExitErr = err
		if err != nil {
			proc.Status = StatusError
		} else {
			proc.Status = StatusStopped
		}
	}()

	return proc, nil
}

func (m *manager) Stop(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("failed to find process %d: %w", pid, err)
	}

	if err := p.Signal(syscall.SIGTERM); err != nil && m.IsRunning(pid) {
		if err := p.Kill(); err != nil {
			return fmt.Errorf("failed to stop process %d: %w", pid, err)
		}
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !m.IsRunning(pid) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}

	if m.IsRunning(pid) {
		if err := p.Kill(); err != nil {
			return fmt.Errorf("failed to force kill process %d: %w", pid, err)
		}
	}

	return nil
}

func (m *manager) StopTree(pid int) error {
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !m.IsRunning(pid) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	return nil
}

func (m *manager) IsRunning(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}

	err = p.Signal(syscall.Signal(0))
	return err == nil
}

func (m *manager) Run(config StartConfig) ([]byte, error) {
	if config.Executable == "" {
		return nil, fmt.Errorf("executable path is required")
	}
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, config.Executable, config.Args...)
	cmd.Dir = config.Directory
	cmd.Env = config.Environment
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s failed: %w", config.Executable, err)
	}
	return out, nil
}
