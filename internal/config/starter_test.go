package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform"
)

func TestStarterIsValid(t *testing.T) {
	cfg, err := Parse("starter", Starter())
	require.NoError(t, err)
	assert.Equal(t, Version, cfg.Version)
	assert.NoError(t, cfg.CheckSecrets(lookupFrom(nil)))
}

func TestStarterReturnsACopy(t *testing.T) {
	b := Starter()
	b[0] = 'X'
	assert.NotEqual(t, byte('X'), Starter()[0])
}

func TestWriteStarterCreatesPrivateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "devtrack", "config")
	require.NoError(t, WriteStarter(path))

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, Starter(), got)
	assert.NoError(t, platform.CheckPrivateFile(path))
	_, err = Load(path)
	assert.NoError(t, err)
}

func TestWriteStarterRefusesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	require.NoError(t, os.WriteFile(path, []byte("mine"), 0o600))

	err := WriteStarter(path)
	assert.ErrorContains(t, err, "already exists")
	got, _ := os.ReadFile(path)
	assert.Equal(t, "mine", string(got))
}
