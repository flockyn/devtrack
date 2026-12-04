package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// AppName is the directory name DevTrack uses under each base directory.
const AppName = "devtrack"

// Config file names, in the order they are looked up.
const (
	ConfigFileName    = "config"
	AltConfigFileName = "config.toml"
)

// ErrNoHome is returned when a path depends on the home directory and none is known.
var ErrNoHome = errors.New("home directory is unknown; set DEVTRACK_HOME")

// Env is everything path resolution reads from the system.
type Env struct {
	// Lookup reads an environment variable, like os.LookupEnv.
	Lookup func(key string) (string, bool)
	// Home is the user's home directory. It may be empty when DEVTRACK_HOME is set.
	Home string
	// GOOS is the target operating system, like runtime.GOOS.
	GOOS string
}

// SystemEnv returns the Env of the running process.
func SystemEnv() Env {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return Env{Lookup: os.LookupEnv, Home: home, GOOS: runtime.GOOS}
}

// FoldsCase reports whether paths on e's system usually ignore case, as on
// macOS and Windows.
func (e Env) FoldsCase() bool {
	return e.GOOS == "darwin" || e.GOOS == "windows"
}

func (e Env) get(key string) string {
	if e.Lookup == nil {
		return ""
	}
	v, _ := e.Lookup(key)
	return v
}

// Paths holds the directories DevTrack uses.
type Paths struct {
	Config string // holds the config file
	Data   string // events and other data worth keeping
	State  string // checkpoints, locks, tokens
}

// DefaultPaths resolves the directories for the running process.
func DefaultPaths() (Paths, error) {
	return ResolvePaths(SystemEnv())
}

// ResolvePaths resolves the directories for env. It returns ErrNoHome when a
// directory falls back to the home directory and env.Home is empty.
func ResolvePaths(env Env) (Paths, error) {
	if home := env.get("DEVTRACK_HOME"); home != "" {
		return homePaths(filepath.Clean(home)), nil
	}
	if env.GOOS == "windows" {
		return windowsPaths(env)
	}
	return xdgPaths(env)
}

func homePaths(home string) Paths {
	return Paths{
		Config: filepath.Join(home, "config"),
		Data:   filepath.Join(home, "data"),
		State:  filepath.Join(home, "state"),
	}
}

func xdgPaths(env Env) (Paths, error) {
	cfg, err := xdgDir(env, "XDG_CONFIG_HOME", ".config")
	if err != nil {
		return Paths{}, err
	}
	data, err := xdgDir(env, "XDG_DATA_HOME", filepath.Join(".local", "share"))
	if err != nil {
		return Paths{}, err
	}
	state, err := xdgDir(env, "XDG_STATE_HOME", filepath.Join(".local", "state"))
	if err != nil {
		return Paths{}, err
	}
	return Paths{Config: cfg, Data: data, State: state}, nil
}

// xdgDir returns AppName under the directory in key, or under Home/fallback
// when key is unset or holds a relative path.
func xdgDir(env Env, key, fallback string) (string, error) {
	base, err := xdgBase(env, key, fallback)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, AppName), nil
}

// xdgBase returns the directory in key, or Home/fallback when key is unset
// or holds a relative path.
func xdgBase(env Env, key, fallback string) (string, error) {
	if v := env.get(key); filepath.IsAbs(v) {
		return v, nil
	}
	if env.Home == "" {
		return "", ErrNoHome
	}
	return filepath.Join(env.Home, fallback), nil
}

func windowsPaths(env Env) (Paths, error) {
	roaming, err := windowsDir(env, "APPDATA", filepath.Join("AppData", "Roaming"))
	if err != nil {
		return Paths{}, err
	}
	local, err := windowsDir(env, "LOCALAPPDATA", filepath.Join("AppData", "Local"))
	if err != nil {
		return Paths{}, err
	}
	return Paths{
		Config: filepath.Join(roaming, AppName),
		Data:   filepath.Join(local, AppName, "data"),
		State:  filepath.Join(local, AppName, "state"),
	}, nil
}

func windowsDir(env Env, key, fallback string) (string, error) {
	if v := env.get(key); v != "" {
		return v, nil
	}
	if env.Home == "" {
		return "", ErrNoHome
	}
	return filepath.Join(env.Home, fallback), nil
}

// ConfigFile returns the config file in p.Config. It prefers "config" over
// "config.toml". When neither exists it returns the "config" path and found=false.
func (p Paths) ConfigFile() (path string, found bool, err error) {
	return FindConfigFile(p.Config)
}

// FindConfigFile looks for "config", then "config.toml", in dir. When neither
// exists it returns the "config" path and found=false.
func FindConfigFile(dir string) (path string, found bool, err error) {
	for _, name := range []string{ConfigFileName, AltConfigFileName} {
		candidate := filepath.Join(dir, name)
		_, err := os.Stat(candidate)
		if err == nil {
			return candidate, true, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", false, fmt.Errorf("look for config file: %w", err)
		}
	}
	return filepath.Join(dir, ConfigFileName), false, nil
}

// RemoveData deletes the data directory and everything in it.
func (p Paths) RemoveData() error {
	if err := os.RemoveAll(p.Data); err != nil {
		return fmt.Errorf("remove data: %w", err)
	}
	return nil
}

// ExpandHome replaces a leading ~ in path with home and requires an absolute
// result.
func ExpandHome(path, home string) (string, error) {
	dir := path
	if dir == "~" || strings.HasPrefix(dir, "~/") || strings.HasPrefix(dir, `~\`) {
		if home == "" {
			return "", fmt.Errorf("%q: home directory is unknown", path)
		}
		dir = filepath.Join(home, dir[1:])
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("%q: not an absolute path", path)
	}
	return filepath.Clean(dir), nil
}
