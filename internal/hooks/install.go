package hooks

import (
	"context"
	"errors"
	"path/filepath"
)

// ErrNoRoots is returned by Install when no root is given.
var ErrNoRoots = errors.New("no roots to install hooks for")

// Installer adds DevTrack's hooks to the repositories under the roots, and removes them.
type Installer struct {
	Dir          string // holds the include file and the shims; removed on uninstall
	GlobalConfig string // the global Git config file
	Home         string // replaces a leading ~ in roots and core.hooksPath
	FoldCase     bool   // match roots case-insensitively, as on macOS and Windows
}

// Result describes what Install set up.
type Result struct {
	Conditions []string  // the includeIf conditions in the global config
	Binary     string    // the binary the shims call
	Previous   string    // the core.hooksPath the shims pass through to, if any
	Findings   []Finding // hook managers used under the roots
}

// HooksDir returns the directory core.hooksPath points to.
func (in Installer) HooksDir() string { return filepath.Join(in.Dir, "hooks") }

// IncludeFile returns the file the global config includes for the roots.
func (in Installer) IncludeFile() string { return filepath.Join(in.Dir, "config") }

// Install writes shims calling binary, then includes them from the global
// config for the repositories under roots. Running it again updates both.
func (in Installer) Install(ctx context.Context, roots []string, binary string) (Result, error) {
	return Result{}, nil
}

// previousHooksPath returns the core.hooksPath set in the global config,
// outside DevTrack's block, or else in the system config.
func (in Installer) previousHooksPath(ctx context.Context) (string, error) {
	return "", nil
}
