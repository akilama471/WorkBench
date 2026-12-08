package common

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/runtime"
)

var semverPattern = regexp.MustCompile(`(\d+\.\d+\.\d+)`)

// Spec parameterizes a versioned language runtime (e.g. Node.js, Python).
type Spec struct {
	ID               string
	Name             string
	BinBaseDir       string
	ActiveLink       string
	Markers          []string
	SystemCandidates []string
	Log              *logger.Logger
}

// Base implements runtime.Runtime using Spec.
type Base struct {
	spec Spec

	sysOnce sync.Once
	sysVer  *runtime.Version
}

// NewBase creates a versioned runtime manager from spec.
func NewBase(spec Spec) *Base {
	return &Base{spec: spec}
}

func (b *Base) ID() string   { return b.spec.ID }
func (b *Base) Name() string { return b.spec.Name }

func (b *Base) InstalledVersions() ([]runtime.Version, error) {
	entries, err := os.ReadDir(b.spec.BinBaseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s bin dir: %w", b.spec.Name, err)
	}

	active, _ := b.activeVersionString()
	var versions []runtime.Version
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		ver := ExtractVersion(entry.Name())
		if ver == "" {
			continue
		}
		fullPath := filepath.Join(b.spec.BinBaseDir, entry.Name())
		if !b.hasMarker(fullPath) {
			continue
		}
		versions = append(versions, runtime.Version{
			Version:     ver,
			Path:        fullPath,
			IsActive:    ver == active,
			IsInstalled: true,
		})
	}

	sort.Slice(versions, func(i, j int) bool {
		return versions[i].Version > versions[j].Version
	})

	if sys := b.systemVersion(); sys != nil {
		v := *sys
		v.IsActive = active == ""
		versions = append(versions, v)
	}
	return versions, nil
}

func (b *Base) ActiveVersion() (*runtime.Version, error) {
	active, err := b.activeVersionString()
	if err != nil {
		return nil, err
	}
	versions, err := b.InstalledVersions()
	if err != nil {
		return nil, err
	}
	if active == "" {
		for _, v := range versions {
			if strings.HasSuffix(v.Version, " (system)") {
				v.IsActive = true
				return &v, nil
			}
		}
		return nil, nil
	}
	for _, v := range versions {
		if v.Version == active {
			v.IsActive = true
			return &v, nil
		}
	}
	return nil, nil
}

func (b *Base) Use(version string) error {
	version = strings.TrimSpace(version)
	if version == "" {
		return runtime.ErrInvalidVersion
	}

	if strings.HasSuffix(version, " (system)") {
		_ = os.Remove(b.spec.ActiveLink)
		_ = os.Remove(b.spec.ActiveLink + ".txt")
		if b.spec.Log != nil {
			b.spec.Log.Info(logger.CategoryRuntime, b.spec.Name+" switched to system default", "version", version)
		}
		return nil
	}

	versions, err := b.InstalledVersions()
	if err != nil {
		return err
	}

	var target *runtime.Version
	for i := range versions {
		if versions[i].Version == version {
			target = &versions[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("%s %s: %w", b.spec.Name, version, runtime.ErrVersionNotFound)
	}

	if err := os.MkdirAll(filepath.Dir(b.spec.ActiveLink), 0o755); err != nil {
		return fmt.Errorf("create active dir: %w", err)
	}
	_ = os.Remove(b.spec.ActiveLink)

	if err := os.Symlink(target.Path, b.spec.ActiveLink); err != nil {
		// Fall back to a marker file when symlink creation is restricted.
		if wErr := os.WriteFile(b.spec.ActiveLink+".txt", []byte(target.Path), 0o644); wErr != nil {
			return fmt.Errorf("switch %s to %s: %w", b.spec.Name, version, err)
		}
	}

	if b.spec.Log != nil {
		b.spec.Log.Info(logger.CategoryRuntime, b.spec.Name+" version switched", "version", version)
	}
	return nil
}

func (b *Base) hasMarker(dir string) bool {
	if len(b.spec.Markers) == 0 {
		return true
	}
	for _, m := range b.spec.Markers {
		if _, err := os.Stat(filepath.Join(dir, m)); err == nil {
			return true
		}
	}
	return false
}

func (b *Base) activeVersionString() (string, error) {
	if target, err := os.Readlink(b.spec.ActiveLink); err == nil {
		return ExtractVersion(filepath.Base(target)), nil
	}
	if data, err := os.ReadFile(b.spec.ActiveLink + ".txt"); err == nil {
		return ExtractVersion(filepath.Base(strings.TrimSpace(string(data)))), nil
	}
	return "", nil
}

// ExtractVersion extracts a semantic version string from a directory name.
func ExtractVersion(s string) string {
	if m := semverPattern.FindString(s); m != "" {
		return m
	}
	return ""
}

// systemVersion probes PATH once for a pre-installed system runtime.
func (b *Base) systemVersion() *runtime.Version {
	b.sysOnce.Do(func() {
		if len(b.spec.SystemCandidates) == 0 {
			return
		}
		cleanBin := filepath.Clean(b.spec.BinBaseDir)
		for _, cand := range b.spec.SystemCandidates {
			exe, err := exec.LookPath(cand)
			if err != nil || exe == "" {
				continue
			}
			absExe, _ := filepath.Abs(exe)
			if cleanBin != "" && strings.HasPrefix(strings.ToLower(absExe), strings.ToLower(cleanBin)) {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			out, err := exec.CommandContext(ctx, exe, "--version").CombinedOutput()
			cancel()
			if err != nil {
				continue
			}
			ver := ExtractVersion(string(out))
			if ver == "" {
				continue
			}
			b.sysVer = &runtime.Version{
				Version:     ver + " (system)",
				Path:        filepath.Dir(absExe),
				IsInstalled: true,
			}
			return
		}
	})
	return b.sysVer
}
