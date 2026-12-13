package project

import (
	"os"
	"sort"
	"strings"
)

// Project represents a tracked local development project.
type Project struct {
	ID   int64
	Name string
	Path string
	Type string
}

// Slug converts a project name into a DNS-safe label (lowercase, [a-z0-9-],
// collapsed dashes, max 63 chars). Falls back to "project" if empty.
func Slug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	b.Grow(len(s))
	lastDash := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 63 {
		out = strings.TrimRight(out[:63], "-")
	}
	if out == "" {
		return "project"
	}
	return out
}

// DefaultDomain returns the default *.test domain for a project name.
func DefaultDomain(name string) string {
	return Slug(name) + ".test"
}

// SuggestDocumentRoot returns the default web document root for path (the project root directory).
func SuggestDocumentRoot(path, projectType string) string {
	return path
}

// ListSubdirectories returns the sorted names of immediate non-hidden subdirectories in path.
func ListSubdirectories(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		dirs = append(dirs, name)
	}
	sort.Strings(dirs)
	return dirs, nil
}
