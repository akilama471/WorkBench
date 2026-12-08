package site

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const (
	hostsBegin = "# >>> WorkBench (managed) >>>"
	hostsEnd   = "# <<< WorkBench <<<"
)

// SystemHostsPath returns the OS hosts file path.
func SystemHostsPath() string {
	if runtime.GOOS == "windows" {
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		return filepath.Join(root, "System32", "drivers", "etc", "hosts")
	}
	return "/etc/hosts"
}

// SyncHosts updates the managed WorkBench block in hostsPath with domains,
// preserving all other lines in the file.
func SyncHosts(hostsPath string, domains []string) error {
	raw, err := os.ReadFile(hostsPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read hosts file %s: %w", hostsPath, err)
	}

	updated := RenderHostsBlock(string(raw), domains)
	if err := os.WriteFile(hostsPath, []byte(updated), 0o644); err != nil {
		return fmt.Errorf("write hosts file %s (admin rights required): %w", hostsPath, err)
	}
	return nil
}

// RenderHostsBlock replaces or appends the fenced WorkBench block inside existing.
func RenderHostsBlock(existing string, domains []string) string {
	existing = strings.ReplaceAll(existing, "\r\n", "\n")
	lines := strings.Split(existing, "\n")

	var kept []string
	inBlock := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == hostsBegin {
			inBlock = true
			continue
		}
		if trimmed == hostsEnd {
			inBlock = false
			continue
		}
		if !inBlock {
			kept = append(kept, line)
		}
	}

	// Trim trailing blank lines before appending the managed block.
	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}

	unique := uniqueSorted(domains)
	if len(unique) > 0 {
		if len(kept) > 0 {
			kept = append(kept, "")
		}
		kept = append(kept, hostsBegin)
		for _, d := range unique {
			kept = append(kept, fmt.Sprintf("127.0.0.1  %s", d))
			kept = append(kept, fmt.Sprintf("::1        %s", d))
		}
		kept = append(kept, hostsEnd)
	}

	res := strings.Join(kept, "\n")
	if res != "" && !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	if runtime.GOOS == "windows" {
		res = strings.ReplaceAll(res, "\n", "\r\n")
	}
	return res
}

func uniqueSorted(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, d := range in {
		d = strings.TrimSpace(strings.ToLower(d))
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}
