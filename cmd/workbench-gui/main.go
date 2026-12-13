package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/akilama471/WorkBench/internal/app"
	"github.com/akilama471/WorkBench/internal/gui"
	"github.com/akilama471/WorkBench/internal/platform"
	"github.com/akilama471/WorkBench/internal/version"
)

func main() {
	// Answer informational queries before elevation, file-system access or GUI
	// startup so `workbench version` works from any terminal.
	if handleInfoCommand(os.Args[1:]) {
		return
	}

	elevated, err := platform.EnsureElevated()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error requesting administrator privileges: %v\n", err)
		os.Exit(1)
	}
	if !elevated {
		os.Exit(0)
	}

	rootDir := resolveRootDir()

	application, err := app.New(rootDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing WorkBench backend: %v\n", err)
		os.Exit(1)
	}
	defer application.Close()

	if err := application.Startup(); err != nil {
		fmt.Fprintf(os.Stderr, "Error during WorkBench startup: %v\n", err)
		os.Exit(1)
	}

	ui := gui.NewUI(application)
	ui.Run()
}

// handleInfoCommand prints version information for `workbench version` and
// `workbench --version`, returning true when the process should exit.
func handleInfoCommand(args []string) bool {
	if len(args) != 1 {
		return false
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Print(version.Full())
		return true
	default:
		return false
	}
}

func resolveRootDir() string {
	if envRoot := os.Getenv("WORKBENCH_ROOT"); envRoot != "" {
		return envRoot
	}

	exe, err := os.Executable()
	if err == nil {
		return filepath.Dir(exe)
	}

	return "."
}
