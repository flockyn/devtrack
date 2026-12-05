//go:build unix

package platform

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openLockFile(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestTryLockReportsBusyUntilUnlocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	first, second := openLockFile(t, path), openLockFile(t, path)

	ok, err := tryLock(first, false)
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = tryLock(second, false)
	require.NoError(t, err)
	assert.False(t, ok, "second handle must see the lock as busy")

	require.NoError(t, unlock(first))
	ok, err = tryLock(second, false)
	require.NoError(t, err)
	assert.True(t, ok, "unlock must release the lock")
	require.NoError(t, unlock(second))
}

func TestTryLockOnClosedFile(t *testing.T) {
	f := openLockFile(t, filepath.Join(t.TempDir(), "x.lock"))
	require.NoError(t, f.Close())
	ok, err := tryLock(f, false)
	assert.Error(t, err)
	assert.False(t, ok)
}
