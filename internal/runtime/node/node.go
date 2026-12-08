package node

import (
	"path/filepath"

	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/runtime/common"
)

// Runtime manages installed Node.js versions under bin/node/<version>.
type Runtime struct {
	*common.Base
}

// NewRuntime creates a Node.js runtime manager.
func NewRuntime(paths *filesystem.Paths, log *logger.Logger) *Runtime {
	return &Runtime{
		Base: common.NewBase(common.Spec{
			ID:               "node",
			Name:             "Node.js",
			BinBaseDir:       filepath.Join(paths.Bin(), "node"),
			ActiveLink:       paths.ActiveNode(),
			Markers:          []string{"node.exe", "node", filepath.Join("bin", "node")},
			SystemCandidates: []string{"node"},
			Log:              log,
		}),
	}
}
