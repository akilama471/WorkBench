package process

import "time"

type Status int

const (
	StatusUnknown Status = iota
	StatusStopped
	StatusRunning
	StatusError
)

type StartConfig struct {
	Executable  string
	Args        []string
	Directory   string
	Environment []string
	// StdoutPath and StderrPath, when non-empty, redirect process output to
	// those files (opened in append mode). When both point to the same path,
	// a single file descriptor is shared.
	StdoutPath string
	StderrPath string
	// Timeout bounds Run() calls. Zero defaults to 30 seconds.
	Timeout time.Duration
}

type Process struct {
	PID        int
	Executable string
	Status     Status

	// Done is closed when the started process exits. May be nil for externally
	// constructed or mocked Process values.
	Done    <-chan struct{}
	ExitErr error

	// closeHandle releases OS resources (e.g. Windows Job Object) on StopTree.
	closeHandle func()
}
