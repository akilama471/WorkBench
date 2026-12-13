//go:build !windows

// Package winsvc manages the optional Windows auto-start service. On other
// platforms every operation reports ErrUnsupported so the rest of the
// application still compiles and runs.
package winsvc

import (
	"errors"

	"github.com/akilama471/WorkBench/internal/app"
)

// ErrUnsupported is returned by all service operations on non-Windows hosts.
var ErrUnsupported = errors.New("windows services are not supported on this platform")

func RunAsService(_ *app.Application, _ []string, _ int) error {
	return ErrUnsupported
}

func InstallService(_ int, _ []string) error {
	return ErrUnsupported
}

func RemoveService() error {
	return ErrUnsupported
}

func IsServiceInstalled() bool {
	return false
}

func GetServiceConfig() (int, []string, error) {
	return 0, nil, ErrUnsupported
}

func ElevateAndInstall(_ int, _ []string) error {
	return ErrUnsupported
}

func ElevateAndRemove() error {
	return ErrUnsupported
}
