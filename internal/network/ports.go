package network

import (
	"fmt"
	"net"
)

// OwnerInfo describes the process holding a listening TCP port.
type OwnerInfo struct {
	PID  int
	Name string
}

// Checker abstracts port availability and ownership checks for testability.
type Checker interface {
	IsFree(port int) bool
	Owner(port int) (OwnerInfo, bool)
	FindFree(start int) (int, error)
}

type systemChecker struct{}

// NewChecker returns the OS-backed port checker.
func NewChecker() Checker {
	return &systemChecker{}
}

// IsFree reports whether a local TCP port can be bound.
func (c *systemChecker) IsFree(port int) bool {
	return IsFree(port)
}

// Owner returns the process owning a listening TCP port, if detectable.
func (c *systemChecker) Owner(port int) (OwnerInfo, bool) {
	return Owner(port)
}

// FindFree returns the first available TCP port >= start.
func (c *systemChecker) FindFree(start int) (int, error) {
	return FindFree(start)
}

// IsFree reports whether port is available for local TCP binding.
func IsFree(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// FindFree scans upward from start for an available TCP port.
func FindFree(start int) (int, error) {
	if start < 1 {
		start = 1024
	}
	for p := start; p <= 65535; p++ {
		if IsFree(p) {
			return p, nil
		}
	}
	return 0, fmt.Errorf("no free TCP port found starting at %d", start)
}
