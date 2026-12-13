package platform

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// EditorInfo describes an auto-detected or configured code editor.
type EditorInfo struct {
	ID         string
	Name       string
	Executable string
	Args       []string
}

type editorCandidate struct {
	id    string
	name  string
	names []string
}

var defaultEditorCandidates = []editorCandidate{
	{id: "vscode", name: "VS Code", names: []string{"code", "code.cmd", "code.exe"}},
	{id: "cursor", name: "Cursor", names: []string{"cursor", "cursor.cmd", "cursor.exe"}},
	{id: "zed", name: "Zed", names: []string{"zed", "zed.exe"}},
	{id: "phpstorm", name: "PhpStorm", names: []string{"phpstorm", "phpstorm.cmd", "phpstorm64.exe"}},
	{id: "idea", name: "IntelliJ IDEA", names: []string{"idea", "idea.cmd", "idea64.exe"}},
	{id: "webstorm", name: "WebStorm", names: []string{"webstorm", "webstorm.cmd", "webstorm64.exe"}},
	{id: "goland", name: "GoLand", names: []string{"goland", "goland.cmd", "goland64.exe"}},
	{id: "pycharm", name: "PyCharm", names: []string{"pycharm", "pycharm.cmd", "pycharm64.exe"}},
	{id: "clion", name: "CLion", names: []string{"clion", "clion.cmd", "clion64.exe"}},
	{id: "rider", name: "Rider", names: []string{"rider", "rider.cmd", "rider64.exe"}},
	{id: "subl", name: "Sublime Text", names: []string{"subl", "subl.exe"}},
	{id: "notepadpp", name: "Notepad++", names: []string{"notepad++", "notepad++.exe"}},
}

type envProbe struct {
	lookPath func(string) (string, error)
	stat     func(string) (os.FileInfo, error)
	glob     func(string) ([]string, error)
	goos     string
	getenv   func(string) string
}

func defaultProbe() envProbe {
	return envProbe{
		lookPath: exec.LookPath,
		stat:     os.Stat,
		glob:     filepath.Glob,
		goos:     runtime.GOOS,
		getenv:   os.Getenv,
	}
}

// DetectEditors returns all supported code editors found on this machine.
func DetectEditors() []EditorInfo {
	return detectEditors(defaultProbe())
}

func detectEditors(p envProbe) []EditorInfo {
	var found []EditorInfo
	seen := make(map[string]bool)

	for _, cand := range defaultEditorCandidates {
		if exe := findCandidate(p, cand); exe != "" {
			if seen[cand.id] {
				continue
			}
			seen[cand.id] = true
			found = append(found, EditorInfo{
				ID:         cand.id,
				Name:       cand.name,
				Executable: exe,
			})
		}
	}
	return found
}

func findCandidate(p envProbe, cand editorCandidate) string {
	for _, n := range cand.names {
		if path, err := p.lookPath(n); err == nil && path != "" {
			return path
		}
	}
	if p.goos != "windows" {
		return ""
	}
	for _, path := range windowsKnownPaths(p, cand.id) {
		if info, err := p.stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func windowsKnownPaths(p envProbe, id string) []string {
	localAppData := p.getenv("LOCALAPPDATA")
	progFiles := p.getenv("ProgramFiles")
	progFilesX86 := p.getenv("ProgramFiles(x86)")

	var paths []string
	addIfBase := func(base string, rels ...string) {
		if base == "" {
			return
		}
		for _, r := range rels {
			paths = append(paths, filepath.Join(base, r))
		}
	}

	switch id {
	case "vscode":
		addIfBase(localAppData, filepath.Join("Programs", "Microsoft VS Code", "bin", "code.cmd"))
		addIfBase(progFiles, filepath.Join("Microsoft VS Code", "bin", "code.cmd"))
	case "cursor":
		addIfBase(localAppData,
			filepath.Join("Programs", "cursor", "resources", "app", "bin", "cursor.cmd"),
			filepath.Join("Programs", "Cursor", "Cursor.exe"),
		)
	case "zed":
		addIfBase(localAppData, filepath.Join("Programs", "Zed", "Zed.exe"))
	case "notepadpp":
		addIfBase(progFiles, filepath.Join("Notepad++", "notepad++.exe"))
		addIfBase(progFilesX86, filepath.Join("Notepad++", "notepad++.exe"))
	case "subl":
		addIfBase(progFiles,
			filepath.Join("Sublime Text", "subl.exe"),
			filepath.Join("Sublime Text 3", "subl.exe"),
		)
	case "phpstorm", "idea", "webstorm", "goland", "pycharm", "clion", "rider":
		if localAppData != "" {
			paths = append(paths, filepath.Join(localAppData, "JetBrains", "Toolbox", "scripts", id+".cmd"))
		}
		if progFiles != "" && p.glob != nil {
			exeName := id + "64.exe"
			if matches, err := p.glob(filepath.Join(progFiles, "JetBrains", "*", "bin", exeName)); err == nil {
				paths = append(paths, matches...)
			}
		}
	}
	return paths
}

// ParseCommand splits a command string into executable and arguments,
// supporting double and single quotes without invoking a shell.
func ParseCommand(raw string) (string, []string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil, errors.New("editor command is empty")
	}
	var parts []string
	var cur strings.Builder
	var quote rune
	inToken := false

	for _, r := range raw {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inToken = true
		case r == ' ' || r == '\t':
			if inToken {
				parts = append(parts, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}
	if quote != 0 {
		return "", nil, errors.New("unclosed quote in editor command")
	}
	if inToken {
		parts = append(parts, cur.String())
	}
	if len(parts) == 0 {
		return "", nil, errors.New("editor command is empty")
	}
	return parts[0], parts[1:], nil
}

// ResolveEditor returns the configured editor if override is non-empty,
// or the first auto-detected editor.
func ResolveEditor(override string) (EditorInfo, error) {
	return resolveEditor(defaultProbe(), override)
}

func resolveEditor(p envProbe, override string) (EditorInfo, error) {
	override = strings.TrimSpace(override)
	if override != "" {
		exe, args, err := ParseCommand(override)
		if err != nil {
			return EditorInfo{}, err
		}
		resolved := exe
		if strings.ContainsAny(exe, `/\`) {
			if info, err := p.stat(exe); err != nil || info.IsDir() {
				return EditorInfo{}, fmt.Errorf("configured editor not found: %s", exe)
			}
		} else {
			path, err := p.lookPath(exe)
			if err != nil {
				return EditorInfo{}, fmt.Errorf("configured editor %q not found on PATH: %w", exe, err)
			}
			resolved = path
		}
		return EditorInfo{
			ID:         "custom",
			Name:       filepath.Base(resolved),
			Executable: resolved,
			Args:       args,
		}, nil
	}

	detected := detectEditors(p)
	if len(detected) == 0 {
		return EditorInfo{}, errors.New("no supported code editor detected (configure one in Settings)")
	}
	return detected[0], nil
}

// OpenInEditor opens a directory or file in the configured or auto-detected editor.
func OpenInEditor(override, targetPath string) error {
	if _, err := os.Stat(targetPath); err != nil {
		return fmt.Errorf("target path %s: %w", targetPath, err)
	}
	ed, err := ResolveEditor(override)
	if err != nil {
		return err
	}

	args := append([]string(nil), ed.Args...)
	args = append(args, targetPath)

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(ed.Executable))
		if ext == ".cmd" || ext == ".bat" {
			cmdArgs := append([]string{"/c", ed.Executable}, args...)
			cmd = exec.Command("cmd.exe", cmdArgs...)
		} else {
			cmd = exec.Command(ed.Executable, args...)
		}
	} else {
		cmd = exec.Command(ed.Executable, args...)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to launch %s: %w", ed.Name, err)
	}
	return nil
}

// OpenURL opens an http:// or https:// URL in the default system browser.
func OpenURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid URL %q", rawURL)
	}
	return openURL(u.String())
}

// OpenFolder opens an existing directory in the OS file manager.
func OpenFolder(dirPath string) error {
	info, err := os.Stat(dirPath)
	if err != nil {
		return fmt.Errorf("folder %s: %w", dirPath, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", dirPath)
	}
	return openFolder(dirPath)
}

// OpenPath opens an existing file or directory using the OS default handler.
func OpenPath(target string) error {
	if _, err := os.Stat(target); err != nil {
		return fmt.Errorf("path %s: %w", target, err)
	}
	return openPath(target)
}
