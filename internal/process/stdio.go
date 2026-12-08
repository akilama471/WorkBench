package process

import (
	"fmt"
	"os"
	"path/filepath"
)

// openLogFiles opens stdout/stderr files for redirection. If both paths are
// identical, one file handle is shared. Returns a cleanup func to close them.
func openLogFiles(stdoutPath, stderrPath string) (stdout, stderr *os.File, cleanup func(), err error) {
	var opened []*os.File
	closeAll := func() {
		for _, f := range opened {
			_ = f.Close()
		}
	}

	openOne := func(p string) (*os.File, error) {
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return nil, fmt.Errorf("create log dir: %w", err)
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return nil, fmt.Errorf("open log file %s: %w", p, err)
		}
		opened = append(opened, f)
		return f, nil
	}

	if stdoutPath != "" {
		stdout, err = openOne(stdoutPath)
		if err != nil {
			closeAll()
			return nil, nil, nil, err
		}
	}
	if stderrPath != "" {
		if stderrPath == stdoutPath && stdout != nil {
			stderr = stdout
		} else {
			stderr, err = openOne(stderrPath)
			if err != nil {
				closeAll()
				return nil, nil, nil, err
			}
		}
	}

	return stdout, stderr, closeAll, nil
}
