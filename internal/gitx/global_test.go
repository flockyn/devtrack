package gitx

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform"
)

func fakeEnv(home string, vars map[string]string) platform.Env {
	return platform.Env{
		Lookup: func(key string) (string, bool) {
			v, ok := vars[key]
			return v, ok
		},
		Home: home,
	}
}

func TestGlobalConfigPath(t *testing.T) {
	home := t.TempDir()
	user := filepath.Join(home, ".gitconfig")
	xdg := filepath.Join(home, ".config", "git", "config")

	got, err := GlobalConfigPath(fakeEnv(home, nil))
	require.NoError(t, err)
	assert.Equal(t, user, got, "neither exists: ~/.gitconfig")

	require.NoError(t, os.MkdirAll(filepath.Dir(xdg), 0o755))
	require.NoError(t, os.WriteFile(xdg, nil, 0o644))
	got, err = GlobalConfigPath(fakeEnv(home, nil))
	require.NoError(t, err)
	assert.Equal(t, xdg, got, "only the XDG file exists")

	require.NoError(t, os.WriteFile(user, nil, 0o644))
	got, err = GlobalConfigPath(fakeEnv(home, nil))
	require.NoError(t, err)
	assert.Equal(t, user, got, "both exist: ~/.gitconfig")
}

func TestGlobalConfigPathHonoursVariables(t *testing.T) {
	home := t.TempDir()
	other := t.TempDir()
	xdg := filepath.Join(other, "git", "config")
	require.NoError(t, os.MkdirAll(filepath.Dir(xdg), 0o755))
	require.NoError(t, os.WriteFile(xdg, nil, 0o644))

	got, err := GlobalConfigPath(fakeEnv(home, map[string]string{"XDG_CONFIG_HOME": other}))
	require.NoError(t, err)
	assert.Equal(t, xdg, got)

	got, err = GlobalConfigPath(fakeEnv("", map[string]string{"HOME": other}))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(other, ".gitconfig"), got, "$HOME wins over the OS home")

	got, err = GlobalConfigPath(fakeEnv(home, map[string]string{"GIT_CONFIG_GLOBAL": "/custom/config"}))
	require.NoError(t, err)
	assert.Equal(t, "/custom/config", got)
}

func TestGlobalConfigPathWithoutHome(t *testing.T) {
	_, err := GlobalConfigPath(platform.Env{})
	assert.ErrorIs(t, err, ErrNoGlobalConfig)
}
