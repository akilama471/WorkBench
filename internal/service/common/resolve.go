package common

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ResolveActiveOrLatestBinDir checks activeFile for a pinned version under
// baseDir; if missing or invalid, it falls back to ResolveBinDir.
func ResolveActiveOrLatestBinDir(baseDir, activeFile string, markerSubpaths ...string) (binDir, version string) {
	if activeFile != "" {
		if data, err := os.ReadFile(activeFile); err == nil {
			ver := strings.TrimSpace(string(data))
			ver = strings.TrimPrefix(ver, "\xef\xbb\xbf")
			ver = strings.ReplaceAll(ver, "\x00", "")
			ver = strings.TrimSpace(ver)
			if ver != "" {
				cand := filepath.Join(baseDir, ver)
				if info, err := os.Stat(cand); err == nil && info.IsDir() {
					if len(markerSubpaths) == 0 {
						return cand, ver
					}
					for _, sub := range markerSubpaths {
						if _, err := os.Stat(filepath.Join(cand, sub)); err == nil {
							return cand, ver
						}
					}
				}
			}
		}
	}
	return ResolveBinDir(baseDir, markerSubpaths...)
}

// ResolveBinDir finds the installed directory under baseDir. If a versioned
// subdirectory contains any of markerSubpaths, the highest sorted version is
// returned; otherwise baseDir is returned.
func ResolveBinDir(baseDir string, markerSubpaths ...string) (binDir, version string) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return baseDir, ""
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))

	for _, name := range dirs {
		cand := filepath.Join(baseDir, name)
		for _, sub := range markerSubpaths {
			if _, err := os.Stat(filepath.Join(cand, sub)); err == nil {
				return cand, name
			}
		}
	}
	return baseDir, ""
}

// ResolveExecutable returns the first existing candidate path relative to binDir.
func ResolveExecutable(binDir string, candidates ...string) string {
	for _, rel := range candidates {
		p := filepath.Join(binDir, rel)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// FindAnyPIDFile returns the first *.pid file in dir if namedPID doesn't exist.
func FindAnyPIDFile(dir, preferredName string) string {
	pref := filepath.Join(dir, preferredName)
	if _, err := os.Stat(pref); err == nil {
		return pref
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".pid") {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}
