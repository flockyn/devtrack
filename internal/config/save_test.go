package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform"
)

// savedFile writes content to a new file with mode perm and returns its path.
func savedFile(t *testing.T, content string, perm os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	require.NoError(t, os.WriteFile(path, []byte(content), perm))
	require.NoError(t, os.Chmod(path, perm))
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

func TestSaveWritesTheNewTextAndLeavesNoTemporaryFile(t *testing.T) {
	was := "version = 1\n"
	path := savedFile(t, was, 0o600)
	require.NoError(t, Save(path, []byte(was), []byte("version = 1\ntimezone = \"UTC\"\n")))

	assert.Equal(t, "version = 1\ntimezone = \"UTC\"\n", readFile(t, path))
	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestSaveRefusesAnInvalidConfigAndWritesNothing(t *testing.T) {
	was := "version = 1\n"
	path := savedFile(t, was, 0o600)
	err := Save(path, []byte(was), []byte("version = 1\n[schedule]\ntime = \"25:00\"\n"))

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "schedule.time", ve.Problems[0].Key)
	assert.Equal(t, 3, ve.Problems[0].Line)
	assert.Equal(t, was, readFile(t, path))

	require.Error(t, Overwrite(path, []byte("version = \n")))
	assert.Equal(t, was, readFile(t, path))
}

func TestSaveRefusesAFileChangedOnDiskUnlessOverwriting(t *testing.T) {
	path := savedFile(t, "version = 1\n# edited elsewhere\n", 0o600)
	err := Save(path, []byte("version = 1\n"), []byte("version = 1\ntimezone = \"UTC\"\n"))
	assert.True(t, errors.Is(err, ErrChanged), "%v", err)
	assert.Equal(t, "version = 1\n# edited elsewhere\n", readFile(t, path))

	require.NoError(t, Overwrite(path, []byte("version = 1\ntimezone = \"UTC\"\n")))
	assert.Equal(t, "version = 1\ntimezone = \"UTC\"\n", readFile(t, path))
}

func TestSaveKeepsTheOwnersPermissionsAndAlwaysMakesTheFilePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are Unix permissions")
	}
	mode := func(path string) os.FileMode {
		info, err := os.Stat(path)
		require.NoError(t, err)
		return info.Mode().Perm()
	}
	was := "version = 1\n"
	for perm, want := range map[os.FileMode]os.FileMode{0o600: 0o600, 0o400: 0o400, 0o640: 0o600, 0o644: 0o600} {
		path := savedFile(t, was, perm)
		require.NoError(t, Save(path, []byte(was), []byte("version = 1\ntimezone = \"UTC\"\n")))
		assert.Equal(t, want, mode(path), "from %o", perm)
	}

	path := savedFile(t, was, 0o640)
	require.NoError(t, Save(path, []byte(was), []byte("version = 1\n[[hosts]]\ntype = \"github\"\ntoken = \"ghp_literal\"\n")))
	assert.Equal(t, os.FileMode(0o600), mode(path), "a literal secret makes the file private")
}

func TestSaveLeavesAFileThatPassesThePrivateFileCheckOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("checks Windows ACLs")
	}
	was := "version = 1\n"
	path := savedFile(t, was, 0o600)
	require.NoError(t, platform.FixPrivateFile(path))
	require.NoError(t, Save(path, []byte(was), []byte("version = 1\ntimezone = \"UTC\"\n")))
	assert.NoError(t, platform.CheckPrivateFile(path))
}

func TestSaveThroughASymlinkKeepsTheLinkAndChangesTheTarget(t *testing.T) {
	was := "version = 1\n"
	target := savedFile(t, was, 0o600)
	link := filepath.Join(t.TempDir(), "config.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks cannot be made here: %v", err)
	}
	require.NoError(t, Save(link, []byte(was), []byte("version = 1\ntimezone = \"UTC\"\n")))

	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "the link stays a link")
	assert.Equal(t, "version = 1\ntimezone = \"UTC\"\n", readFile(t, target))
}
