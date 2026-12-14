//go:build windows

package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/akilama471/WorkBench/internal/winsvc"
)

// The GUI process never handles the "service" command itself; only the CLI
// binary does. Elevating the GUI executable would silently do nothing, so we
// locate the sibling CLI binary and elevate that instead.

func cliExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(exe)

	candidates := []string{"workbench-cli.exe", "workbench-cli"}
	for _, name := range candidates {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}

	return "", fmt.Errorf("could not find workbench-cli.exe next to %s; rebuild the CLI binary and try again", filepath.Base(exe))
}

func elevate(args string) error {
	exe, err := cliExecutable()
	if err != nil {
		return err
	}

	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	exePtr, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	argPtr, err := syscall.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	cwdPtr, _ := syscall.UTF16PtrFromString(cwd)

	if err := windows.ShellExecute(0, verb, exePtr, argPtr, cwdPtr, windows.SW_NORMAL); err != nil {
		return fmt.Errorf("failed to request administrator approval: %v", err)
	}
	return nil
}

// EnableAutoStart installs or updates the Windows service through the elevated
// CLI. delaySeconds is a decimal string as entered in the settings page.
func EnableAutoStart(delaySeconds string, services []string) error {
	delayMs := 10000
	if s := strings.TrimSpace(delaySeconds); s != "" {
		sec, err := strconv.Atoi(s)
		if err != nil || sec < 0 {
			return fmt.Errorf("invalid start delay %q", delaySeconds)
		}
		delayMs = sec * 1000
	}

	args := fmt.Sprintf("service install %d", delayMs)
	if len(services) > 0 {
		args += " " + strings.Join(services, " ")
	}
	return elevate(args)
}

func DisableAutoStart() error {
	return elevate("service remove")
}

func IsAutoStartEnabled() bool {
	return winsvc.IsServiceInstalled()
}

func autoStartSupported() bool {
	return true
}
