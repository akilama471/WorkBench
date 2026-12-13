// Package version exposes WorkBench build-time metadata.
//
// The string variables below are overridden at link time, for example:
//
//	go build -ldflags "-X github.com/akilama471/WorkBench/internal/version.Version=1.2.3 \
//	 -X github.com/akilama471/WorkBench/internal/version.Commit=abc1234 \
//	 -X github.com/akilama471/WorkBench/internal/version.Date=2026-12-13T00:00:00Z \
//	 -X github.com/akilama471/WorkBench/internal/version.BuildType=release" \
//	 ./cmd/workbench-cli
//
// The defaults are used by `go run` and tests so that a plain build still reports
// that it is not an official release.
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

// Overridden at build time via -ldflags "-X ...". They must stay as package-level
// string variables: -X cannot change constants.
var (
	// Version is the semantic version of the build (for example "0.1.0-beta.1").
	Version = "dev"
	// Commit is the short VCS revision the binary was built from.
	Commit = "unknown"
	// Date is the UTC build timestamp.
	Date = "unknown"
	// BuildType describes how the binary was produced ("source" or "release").
	BuildType = "source"
)

// String returns a single-line, human-readable version summary.
func String() string {
	return fmt.Sprintf("%s (commit %s, built %s, %s)",
		Version, commit(), Date, runtime.Version())
}

// Full returns a multi-line version report used by `workbench version`.
func Full() string {
	return fmt.Sprintf(
		"WorkBench %s\ncommit:  %s\nbuilt:   %s\nbuild:   %s\nruntime: %s %s/%s\n",
		Version, commit(), Date, BuildType,
		runtime.Version(), runtime.GOOS, runtime.GOARCH,
	)
}

// commit resolves the VCS revision, falling back to the revision embedded by the
// Go toolchain (Go 1.18+) when Commit was not injected at link time.
func commit() string {
	c := strings.TrimSpace(Commit)
	if c != "" && c != "unknown" {
		return c
	}

	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return s.Value[:7]
			}
		}
	}

	return "unknown"
}
