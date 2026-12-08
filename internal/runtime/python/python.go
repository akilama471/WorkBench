package python

import (
	"path/filepath"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/runtime/common"
)

// Runtime manages installed Python versions under bin/python/<version>.
type Runtime struct {
	*common.Base
}

// NewRuntime creates a Python runtime manager.
func NewRuntime(paths *filesystem.Paths, log *logger.Logger) *Runtime {
	return &Runtime{
		Base: common.NewBase(common.Spec{
			ID:               "python",
			Name:             "Python",
			BinBaseDir:       filepath.Join(paths.Bin(), "python"),
			ActiveLink:       paths.ActivePython(),
			Markers:          []string{"python.exe", "python3", "python", filepath.Join("bin", "python3")},
			SystemCandidates: []string{"python", "python3"},
			Log:              log,
		}),
	}
}
