// Command scripts is WorkBench's cross-platform build helper.
//
// It replaces the need for GNU Make: everything is a plain Go program, so the
// exact same commands work on Windows, macOS and Linux.
//
// Usage:
//
//	go run ./scripts <command> [flags]
//
// Commands:
//
//	build     Build release-style binaries (default: build/)
//	test      Run go test ./...
//	vet       Run go vet ./...
//	fmt       Run go fmt ./...
//	clean     Remove built binaries (runtime data is never touched)
//	version   Print the version that build would embed
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const versionPkg = "github.com/akilama471/WorkBench/internal/version"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		return
	}

	var err error
	switch args[0] {
	case "build":
		err = runBuild(args[1:])
	case "test":
		err = runGo(append([]string{"test", "./..."}, args[1:]...)...)
	case "vet":
		err = runGo(append([]string{"vet", "./..."}, args[1:]...)...)
	case "fmt", "format":
		err = runGo(append([]string{"fmt", "./..."}, args[1:]...)...)
	case "clean":
		err = runClean(args[1:])
	case "version":
		err = runVersion(args[1:])
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `WorkBench build helper

Usage:
  go run ./scripts <command> [flags]

Commands:
  build [flags]   Build release binaries into -out (default build/)
  test            Run go test ./...
  vet             Run go vet ./...
  fmt             Run go fmt ./...
  clean [flags]   Remove built binaries (runtime data is never touched)
  version         Print the version that build would embed

Build flags:
  -version string   Version to embed (default: git describe --tags --always --dirty)
  -out string       Output directory (default "build")

Examples:
  go run ./scripts build
  go run ./scripts build -version 0.1.0-beta.1
  go run ./scripts test
`)
}

// runBuild compiles the CLI and GUI with release ldflags that embed version
// metadata into internal/version.
func runBuild(args []string) error {
	if err := ensureRepoRoot(); err != nil {
		return err
	}

	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	outDir := fs.String("out", "build", "output directory for binaries")
	version := fs.String("version", "", "version to embed (default: git describe)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	v := strings.TrimSpace(*version)
	if v == "" {
		v = gitDescribe()
	}
	commit := gitShortCommit()
	date := gitCommitDate()
	if date == "" {
		date = time.Now().UTC().Format(time.RFC3339)
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %q: %w", *outDir, err)
	}

	// Passed as a single argument to `go build`, so no shell quoting is needed.
	ldflags := strings.Join([]string{
		"-s -w",
		"-X " + versionPkg + ".Version=" + v,
		"-X " + versionPkg + ".Commit=" + commit,
		"-X " + versionPkg + ".Date=" + date,
		"-X " + versionPkg + ".BuildType=release",
	}, " ")

	targets := []struct{ name, pkg string }{
		{"workbench-cli", "./cmd/workbench-cli"},
		{"workbench", "./cmd/workbench-gui"},
	}

	for _, t := range targets {
		dest := filepath.Join(*outDir, t.name+binaryExt())
		fmt.Printf("building %s\n", dest)
		if err := runGo("build", "-trimpath", "-ldflags", ldflags, "-o", dest, t.pkg); err != nil {
			return fmt.Errorf("build %s: %w", t.pkg, err)
		}
	}

	fmt.Printf("\nbuilt into %s\n  version: %s\n  commit:  %s\n  date:    %s\n", *outDir, v, commit, date)
	return nil
}

// runVersion prints the version string that runBuild would embed.
func runVersion(args []string) error {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	version := fs.String("version", "", "version to report (default: git describe)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	v := strings.TrimSpace(*version)
	if v == "" {
		v = gitDescribe()
	}
	fmt.Println(v)
	return nil
}

// runClean removes only the built binaries. The output directory (build/) can
// also contain a live WorkBench environment (bin/, data/, www/, workbench.db)
// when the binaries are run from inside it, so directories and data files are
// never deleted here.
func runClean(args []string) error {
	fs := flag.NewFlagSet("clean", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	outDir := fs.String("out", "build", "output directory for binaries")
	if err := fs.Parse(args); err != nil {
		return err
	}

	entries, err := os.ReadDir(*outDir)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Printf("%s does not exist, nothing to clean\n", *outDir)
			return nil
		}
		return fmt.Errorf("read %q: %w", *outDir, err)
	}

	artifacts := map[string]bool{
		"workbench":         true,
		"workbench-cli":     true,
		"workbench.exe":     true,
		"workbench-cli.exe": true,
	}

	removed := 0
	for _, e := range entries {
		if e.IsDir() || !artifacts[e.Name()] {
			continue
		}
		path := filepath.Join(*outDir, e.Name())
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("remove %s: %w", path, err)
		}
		fmt.Printf("removed %s\n", path)
		removed++
	}

	if removed == 0 {
		fmt.Println("no build artifacts to remove")
	}
	return nil
}

// runGo executes the Go toolchain, streaming its output to the caller.
func runGo(args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func ensureRepoRoot() error {
	if _, err := os.Stat("go.mod"); err != nil {
		wd, _ := os.Getwd()
		return fmt.Errorf("run this command from the WorkBench repository root (no go.mod in %s)", wd)
	}
	return nil
}

func binaryExt() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func gitDescribe() string {
	if v := gitOutput("describe", "--tags", "--always", "--dirty"); v != "" {
		return v
	}
	return "dev"
}

func gitShortCommit() string {
	if c := gitOutput("rev-parse", "--short", "HEAD"); c != "" {
		return c
	}
	return "unknown"
}

func gitCommitDate() string {
	return gitOutput("log", "-1", "--format=%cI")
}

// gitOutput runs git and returns trimmed stdout. Any failure returns "" so
// builds still work outside a git checkout (for example from a source tarball).
func gitOutput(args ...string) string {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
