package gitx

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/platform"
)

// ErrNoGlobalConfig is returned when the global Git config file cannot be located.
var ErrNoGlobalConfig = errors.New("cannot locate the global Git config; set HOME or GIT_CONFIG_GLOBAL")

// GlobalConfigPath returns the file "git config --global" writes to under env:
// $GIT_CONFIG_GLOBAL, else ~/.gitconfig unless only the XDG git/config exists.
func GlobalConfigPath(env platform.Env) (string, error) {
	if p := lookup(env, "GIT_CONFIG_GLOBAL"); p != "" {
		return p, nil
	}
	home := lookup(env, "HOME")
	if home == "" {
		home = env.Home
	}
	if home == "" {
		return "", ErrNoGlobalConfig
	}
	user := filepath.Join(home, ".gitconfig")
	xdg := filepath.Join(home, ".config", "git", "config")
	if v := lookup(env, "XDG_CONFIG_HOME"); v != "" {
		xdg = filepath.Join(v, "git", "config")
	}
	if !exists(user) && exists(xdg) {
		return xdg, nil
	}
	return user, nil
}

func lookup(env platform.Env, key string) string {
	if env.Lookup == nil {
		return ""
	}
	v, _ := env.Lookup(key)
	return v
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
