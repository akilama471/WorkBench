package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSlug(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"My App!", "my-app"},
		{"  hello__world  ", "hello-world"},
		{"Laravel 11 Demo", "laravel-11-demo"},
		{"---", "project"},
		{"", "project"},
		{"日本語", "project"},
		{strings.Repeat("a", 80), strings.Repeat("a", 63)},
	}
	for _, tc := range cases {
		if got := Slug(tc.in); got != tc.want {
			t.Errorf("Slug(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDefaultDomain(t *testing.T) {
	if got := DefaultDomain("My Blog"); got != "my-blog.test" {
		t.Errorf("DefaultDomain = %q, want my-blog.test", got)
	}
}

func TestSuggestDocumentRootAndListSubdirectories(t *testing.T) {
	dir := t.TempDir()
	if got := SuggestDocumentRoot(dir, "php"); got != dir {
		t.Errorf("SuggestDocumentRoot got %q, want %q", got, dir)
	}

	for _, name := range []string{"public", "app", ".git"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := SuggestDocumentRoot(dir, "laravel"); got != dir {
		t.Errorf("SuggestDocumentRoot default = %q, want %q", got, dir)
	}
	dirs, err := ListSubdirectories(dir)
	if err != nil {
		t.Fatalf("ListSubdirectories failed: %v", err)
	}
	if len(dirs) != 2 || dirs[0] != "app" || dirs[1] != "public" {
		t.Errorf("ListSubdirectories = %v, want [app public]", dirs)
	}
}
