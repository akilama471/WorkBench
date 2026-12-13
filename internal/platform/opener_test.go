package platform

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeFileInfo struct{ dir bool }

func (f fakeFileInfo) Name() string       { return "file" }
func (f fakeFileInfo) Size() int64        { return 0 }
func (f fakeFileInfo) Mode() os.FileMode  { return 0o644 }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return f.dir }
func (f fakeFileInfo) Sys() any           { return nil }

func TestParseCommand(t *testing.T) {
	exe, args, err := ParseCommand(`"C:\Program Files\Notepad++\notepad++.exe" -multiInst`)
	if err != nil {
		t.Fatalf("ParseCommand failed: %v", err)
	}
	if exe != `C:\Program Files\Notepad++\notepad++.exe` {
		t.Errorf("exe = %q", exe)
	}
	if len(args) != 1 || args[0] != "-multiInst" {
		t.Errorf("args = %v", args)
	}

	if _, _, err := ParseCommand(`"unclosed`); err == nil {
		t.Error("expected error for unclosed quote")
	}
}

func TestDetectEditorsOrderAndWindowsPaths(t *testing.T) {
	p := envProbe{
		goos: "windows",
		lookPath: func(name string) (string, error) {
			if name == "zed" {
				return `C:\tools\zed.exe`, nil
			}
			return "", errors.New("not found")
		},
		stat: func(path string) (os.FileInfo, error) {
			if filepath.Base(path) == "notepad++.exe" {
				return fakeFileInfo{}, nil
			}
			return nil, os.ErrNotExist
		},
		glob: func(pattern string) ([]string, error) { return nil, nil },
		getenv: func(k string) string {
			if k == "ProgramFiles" {
				return `C:\Program Files`
			}
			return ""
		},
	}

	eds := detectEditors(p)
	if len(eds) != 2 {
		t.Fatalf("got %d editors, want 2: %+v", len(eds), eds)
	}
	if eds[0].ID != "zed" || eds[1].ID != "notepadpp" {
		t.Errorf("unexpected order: %+v", eds)
	}
}

func TestResolveEditorOverride(t *testing.T) {
	p := envProbe{
		goos: "linux",
		lookPath: func(name string) (string, error) {
			if name == "nvim" {
				return "/usr/bin/nvim", nil
			}
			return "", errors.New("not found")
		},
		stat:   func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		getenv: func(string) string { return "" },
	}

	ed, err := resolveEditor(p, "nvim --clean")
	if err != nil {
		t.Fatalf("resolveEditor failed: %v", err)
	}
	if ed.Executable != "/usr/bin/nvim" || len(ed.Args) != 1 || ed.Args[0] != "--clean" {
		t.Errorf("unexpected editor: %+v", ed)
	}
}
