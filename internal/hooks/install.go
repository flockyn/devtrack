package hooks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/flockyn/devtrack/internal/gitx"
)

// ErrNoRoots is returned by Install when no root is given.
var ErrNoRoots = errors.New("no roots to install hooks for")

// ErrNotInstalled is returned by ShimBinary when a recorded hook's shim is missing.
var ErrNotInstalled = errors.New("hooks are not installed")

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
	conds, err := Conditions(roots, in.Home, in.FoldCase)
	if err != nil {
		return Result{}, err
	}
	if len(conds) == 0 {
		return Result{}, ErrNoRoots
	}
	previous, err := in.previousHooksPath(ctx)
	if err != nil {
		return Result{}, err
	}
	if err := in.writeHooks(binary, previous); err != nil {
		return Result{}, err
	}
	b := block{conditions: conds, include: filepath.ToSlash(in.IncludeFile())}
	err = editFile(in.GlobalConfig, func(old []byte, existed bool) ([]byte, bool, error) {
		data, err := withBlock(old, existed, b)
		return data, false, err
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Conditions: conds, Binary: binary, Previous: previous, Findings: in.FindManagers(roots)}, nil
}

// Missing returns the conditions for roots that the global config does not
// include DevTrack's hooks for.
func (in Installer) Missing(roots []string) ([]string, error) {
	conds, err := Conditions(roots, in.Home, in.FoldCase)
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(in.GlobalConfig)
	if err != nil && exists(in.GlobalConfig) {
		return nil, fmt.Errorf("read git config: %w", err)
	}
	s, found, err := findBlock(content)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", in.GlobalConfig, err)
	}
	b := block{include: filepath.ToSlash(in.IncludeFile())}
	var missing []string
	for _, c := range conds {
		if !found || !bytes.Contains(content[s.start:s.end], []byte(b.section(c))) {
			missing = append(missing, c)
		}
	}
	return missing, nil
}

// ShimBinary returns the binary the installed shims call, with forward slashes.
func (in Installer) ShimBinary() (string, error) {
	var binary string
	for _, name := range Recorded {
		shim, err := os.ReadFile(filepath.Join(in.HooksDir(), name))
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%w: no %s hook", ErrNotInstalled, name)
		}
		if err != nil {
			return "", fmt.Errorf("read %s hook: %w", name, err)
		}
		b, ok := shimBinary(shim)
		if !ok {
			return "", fmt.Errorf("the %s hook does not call devtrack", name)
		}
		if binary != "" && b != binary {
			return "", fmt.Errorf("the hooks call different binaries: %s and %s", binary, b)
		}
		binary = b
	}
	return binary, nil
}

// shimBinary returns the binary set in a shim's devtrack= line.
func shimBinary(shim []byte) (string, bool) {
	for line := range strings.Lines(string(shim)) {
		if quoted, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "devtrack="); ok {
			quoted = strings.TrimSuffix(strings.TrimPrefix(quoted, "'"), "'")
			return strings.ReplaceAll(quoted, `'\''`, "'"), true
		}
	}
	return "", false
}

// FindManagers returns the hook managers used in the repositories under roots.
func (in Installer) FindManagers(roots []string) []Finding {
	return Detect(in.dirs(roots))
}

// Uninstall removes what Install added: the block in the global config and Dir.
func (in Installer) Uninstall() error {
	if exists(in.GlobalConfig) {
		if err := editFile(in.GlobalConfig, func(old []byte, _ bool) ([]byte, bool, error) {
			return withoutBlock(old)
		}); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(in.Dir); err != nil {
		return fmt.Errorf("remove hooks: %w", err)
	}
	_ = os.Remove(filepath.Dir(in.Dir)) // only succeeds when nothing else is there
	return nil
}

// previousHooksPath returns the core.hooksPath set in the global config,
// outside DevTrack's block, or else in the system config.
func (in Installer) previousHooksPath(ctx context.Context) (string, error) {
	global, err := os.ReadFile(in.GlobalConfig)
	if err != nil && exists(in.GlobalConfig) {
		return "", fmt.Errorf("read git config: %w", err)
	}
	global, _, err = withoutBlock(global)
	if err != nil {
		return "", fmt.Errorf("%s: %w", in.GlobalConfig, err)
	}
	path, ok, err := gitx.ConfigText(ctx, global, "core.hooksPath")
	if err == nil && !ok {
		path, _, err = gitx.SystemConfig(ctx, "core.hooksPath")
	}
	if err != nil {
		return "", err
	}
	if (path == "~" || strings.HasPrefix(path, "~/")) && in.Home != "" {
		path = filepath.Join(in.Home, path[1:])
	}
	if filepath.Clean(path) == filepath.Clean(in.HooksDir()) {
		return "", nil
	}
	return path, nil
}

// writeHooks replaces the shims and writes the include file pointing to them.
func (in Installer) writeHooks(binary, previous string) error {
	dir := in.HooksDir()
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove old hooks: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create hooks directory: %w", err)
	}
	for _, name := range Names {
		shim, err := Shim(name, binary, previous)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), shim, 0o755); err != nil {
			return fmt.Errorf("write %s hook: %w", name, err)
		}
	}
	include := "# Written by \"devtrack install\"; \"devtrack uninstall\" removes it.\n" +
		"[core]\n\thooksPath = " + quoteValue(filepath.ToSlash(dir)) + "\n"
	if err := os.WriteFile(in.IncludeFile(), []byte(include), 0o644); err != nil {
		return fmt.Errorf("write hooks config: %w", err)
	}
	return nil
}

// dirs returns the roots that expand to a directory path.
func (in Installer) dirs(roots []string) []string {
	var out []string
	for _, r := range roots {
		if d, err := expandRoot(r, in.Home); err == nil {
			out = append(out, d)
		}
	}
	return out
}
