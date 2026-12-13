//go:build windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// EnsureElevated checks whether the current process is running with
// Administrator privileges. If not, it re-launches the executable via
// ShellExecute "runas" (prompting Windows UAC) and returns elevated=false
// so the caller can exit the non-elevated process.
func EnsureElevated() (alreadyElevated bool, err error) {
	if windows.GetCurrentProcessToken().IsElevated() {
		return true, nil
	}

	exe, err := os.Executable()
	if err != nil {
		return false, fmt.Errorf("resolve executable: %w", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}

	var quotedArgs []string
	for _, a := range os.Args[1:] {
		quotedArgs = append(quotedArgs, syscall.EscapeArg(a))
	}
	argStr := strings.Join(quotedArgs, " ")

	verbPtr, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return false, err
	}
	exePtr, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return false, err
	}
	var argPtr *uint16
	if argStr != "" {
		argPtr, err = syscall.UTF16PtrFromString(argStr)
		if err != nil {
			return false, err
		}
	}
	var cwdPtr *uint16
	if cwd != "" {
		cwdPtr, err = syscall.UTF16PtrFromString(cwd)
		if err != nil {
			return false, err
		}
	}

	if err := windows.ShellExecute(0, verbPtr, exePtr, argPtr, cwdPtr, windows.SW_SHOWNORMAL); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return false, fmt.Errorf("administrator privileges declined by user")
		}
		return false, fmt.Errorf("request administrator privileges: %w", err)
	}
	return false, nil
}
