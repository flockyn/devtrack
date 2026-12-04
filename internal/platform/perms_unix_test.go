//go:build unix

package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFileMode(t *testing.T, name string, mode fs.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte("token = \"secret\"\n"), 0o600))
	require.NoError(t, os.Chmod(path, mode))
	return path
}

func TestCheckPrivateFileAccepts(t *testing.T) {
	for _, mode := range []fs.FileMode{0o600, 0o400, 0o700, 0o200} {
		t.Run(mode.String(), func(t *testing.T) {
			assert.NoError(t, CheckPrivateFile(writeFileMode(t, "config", mode)))
		})
	}
}

func TestCheckPrivateFileRejects(t *testing.T) {
	for _, mode := range []fs.FileMode{0o644, 0o640, 0o604, 0o602, 0o620, 0o666, 0o610} {
		t.Run(mode.String(), func(t *testing.T) {
			path := writeFileMode(t, "config", mode)
			err := CheckPrivateFile(path)

			var insecure *InsecureFileError
			require.True(t, errors.As(err, &insecure), "got %v", err)
			assert.Equal(t, path, insecure.Path)
			assert.Equal(t, "chmod 600 "+path, insecure.Fix)
			assert.Contains(t, err.Error(), "fix it with: chmod 600 "+path)
		})
	}
}

func TestCheckPrivateFileWorldReadableMessage(t *testing.T) {
	path := writeFileMode(t, "config", 0o644)
	err := CheckPrivateFile(path)
	require.Error(t, err)
	assert.Equal(t,
		path+" is accessible by group or others (mode 0644, want 0600); fix it with: chmod 600 "+path,
		err.Error())
}

func TestCheckPrivateFileQuotesPath(t *testing.T) {
	path := writeFileMode(t, "my config's", 0o644)
	var insecure *InsecureFileError
	require.ErrorAs(t, CheckPrivateFile(path), &insecure)
	assert.Equal(t, "chmod 600 "+shellQuote(path), insecure.Fix)
	assert.Contains(t, insecure.Fix, `'\''`)
}

func TestCheckPrivateFileMissing(t *testing.T) {
	err := CheckPrivateFile(filepath.Join(t.TempDir(), "missing"))
	require.ErrorIs(t, err, fs.ErrNotExist)
	var insecure *InsecureFileError
	assert.False(t, errors.As(err, &insecure))
}

func TestFixPrivateFile(t *testing.T) {
	path := writeFileMode(t, "config", 0o666)
	require.Error(t, CheckPrivateFile(path))

	require.NoError(t, FixPrivateFile(path))
	require.NoError(t, CheckPrivateFile(path))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o600), info.Mode().Perm())
}

func TestFixPrivateFileMissing(t *testing.T) {
	assert.ErrorIs(t, FixPrivateFile(filepath.Join(t.TempDir(), "missing")), fs.ErrNotExist)
}

func TestShellQuote(t *testing.T) {
	tests := map[string]string{
		"/home/u/.config/devtrack/config": "/home/u/.config/devtrack/config",
		"/a b/config":                     "'/a b/config'",
		"it's":                            `'it'\''s'`,
		"~/config":                        "'~/config'",
		"$HOME/config":                    "'$HOME/config'",
		"":                                "''",
	}
	for in, want := range tests {
		assert.Equal(t, want, shellQuote(in), in)
	}
}
