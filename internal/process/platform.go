//go:build windows

package process

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	createNoWindow               = 0x08000000
	jobObjectExtendedLimitInfo   = 9
	jobObjectLimitKillOnJobClose = 0x00002000
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
)

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type jobObjectExtendedLimitInformation struct {
	BasicLimitInformation jobObjectBasicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

type manager struct {
	mu   sync.Mutex
	jobs map[int]syscall.Handle
}

func NewManager() Manager {
	return &manager{
		jobs: make(map[int]syscall.Handle),
	}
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
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createNoWindow,
	}

	if err := cmd.Start(); err != nil {
		closeLogs()
		return nil, fmt.Errorf("failed to start process %s: %w", config.Executable, err)
	}

	pid := cmd.Process.Pid
	job, err := createKillOnCloseJob(pid)
	if err == nil && job != 0 {
		m.mu.Lock()
		m.jobs[pid] = job
		m.mu.Unlock()
	}

	done := make(chan struct{})
	proc := &Process{
		PID:        pid,
		Executable: config.Executable,
		Status:     StatusRunning,
		Done:       done,
		closeHandle: func() {
			m.releaseJob(pid)
		},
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
		m.releaseJob(pid)
	}()

	return proc, nil
}

func (m *manager) Stop(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("failed to find process %d: %w", pid, err)
	}

	// Best-effort terminate; Windows does not support SIGTERM for GUI/no-window processes.
	if err := p.Kill(); err != nil && m.IsRunning(pid) {
		return fmt.Errorf("failed to stop process %d: %w", pid, err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !m.IsRunning(pid) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}

	if m.IsRunning(pid) {
		return fmt.Errorf("process %d did not exit after kill", pid)
	}
	return nil
}

func (m *manager) StopTree(pid int) error {
	m.mu.Lock()
	job := m.jobs[pid]
	delete(m.jobs, pid)
	m.mu.Unlock()

	if job != 0 {
		_, _, _ = procTerminateJobObject.Call(uintptr(job), 1)
		_ = syscall.CloseHandle(job)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if !m.IsRunning(pid) {
				return nil
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	return m.Stop(pid)
}

func (m *manager) IsRunning(pid int) bool {
	const processQueryLimitedInfo = 0x1000
	handle, err := syscall.OpenProcess(processQueryLimitedInfo, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(handle)

	var exitCode uint32
	if err := syscall.GetExitCodeProcess(handle, &exitCode); err != nil {
		return false
	}
	const stillActive = 259
	return exitCode == stillActive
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
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createNoWindow,
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s failed: %w", config.Executable, err)
	}
	return out, nil
}

func (m *manager) releaseJob(pid int) {
	m.mu.Lock()
	job, ok := m.jobs[pid]
	if ok {
		delete(m.jobs, pid)
	}
	m.mu.Unlock()
	if ok && job != 0 {
		_ = syscall.CloseHandle(job)
	}
}

func createKillOnCloseJob(pid int) (syscall.Handle, error) {
	r1, _, err := procCreateJobObjectW.Call(0, 0)
	if r1 == 0 {
		return 0, err
	}
	job := syscall.Handle(r1)

	var info jobObjectExtendedLimitInformation
	info.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	r2, _, err := procSetInformationJobObject.Call(
		uintptr(job),
		jobObjectExtendedLimitInfo,
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
	)
	if r2 == 0 {
		_ = syscall.CloseHandle(job)
		return 0, err
	}

	const processAllAccess = 0x001F0FFF
	hProc, openErr := syscall.OpenProcess(processAllAccess, false, uint32(pid))
	if openErr != nil {
		_ = syscall.CloseHandle(job)
		return 0, openErr
	}
	defer syscall.CloseHandle(hProc)

	r3, _, err := procAssignProcessToJobObject.Call(uintptr(job), uintptr(hProc))
	if r3 == 0 {
		_ = syscall.CloseHandle(job)
		return 0, err
	}
	return job, nil
}
