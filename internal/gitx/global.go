package gitx

import (
	"errors"

	"github.com/flockyn/devtrack/internal/platform"
)

// ErrNoGlobalConfig is returned when the global Git config file cannot be located.
var ErrNoGlobalConfig = errors.New("cannot locate the global Git config; set HOME or GIT_CONFIG_GLOBAL")

// GlobalConfigPath returns the file "git config --global" writes to under env:
// $GIT_CONFIG_GLOBAL, else ~/.gitconfig unless only the XDG git/config exists.
func GlobalConfigPath(env platform.Env) (string, error) {
	return "", nil
}
