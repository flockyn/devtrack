package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/platform"
)

// useHome points the default config directory at a fresh temporary
// DEVTRACK_HOME and returns the config file path in it.
func useHome(t testing.TB) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("DEVTRACK_HOME", home)
	return filepath.Join(home, "config", platform.ConfigFileName)
}

func TestInitWritesStarterConfig(t *testing.T) {
	path := useHome(t)
	out, err := run(t, "dev", "init", "--no-edit")
	require.NoError(t, err)
	assert.Equal(t, "Wrote "+path+"\n", out)

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, config.Starter(), got)
	assert.NoError(t, platform.CheckPrivateFile(path))
}

func TestInitWritesToConfigFlag(t *testing.T) {
	useHome(t)
	path := filepath.Join(t.TempDir(), "custom.toml")
	_, err := run(t, "dev", "init", "--no-edit", "--config", path)
	require.NoError(t, err)
	assert.FileExists(t, path)
}

func TestInitRefusesExistingConfig(t *testing.T) {
	path := useHome(t)
	alt := filepath.Join(filepath.Dir(path), platform.AltConfigFileName)
	require.NoError(t, os.MkdirAll(filepath.Dir(alt), 0o700))
	require.NoError(t, os.WriteFile(alt, []byte("version = 1\n"), 0o600))

	_, err := run(t, "dev", "init", "--no-edit")
	assert.ErrorContains(t, err, "already exists")
	assert.NoFileExists(t, path)
}

func TestInitReportsEditorFailure(t *testing.T) {
	path := useHome(t)
	t.Setenv("VISUAL", filepath.Join(t.TempDir(), "no-such-editor"))
	_, err := run(t, "dev", "init")
	assert.ErrorContains(t, err, "edit it by hand")
	assert.FileExists(t, path)
}

func TestEditorCommand(t *testing.T) {
	env := map[string]string{}
	lookup := func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
	assert.Equal(t, []string{"vi", "f"}, editorCommand(lookup, "linux", "f"))
	assert.Equal(t, []string{"notepad", "f"}, editorCommand(lookup, "windows", "f"))

	env["EDITOR"] = "nano"
	assert.Equal(t, []string{"nano", "f"}, editorCommand(lookup, "linux", "f"))

	env["VISUAL"] = "code --wait"
	assert.Equal(t, []string{"code", "--wait", "f"}, editorCommand(lookup, "linux", "f"))

	env["VISUAL"] = "  "
	assert.Equal(t, []string{"nano", "f"}, editorCommand(lookup, "linux", "f"))
}
