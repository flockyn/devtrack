package hooks

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

var testBlock = block{
	conditions: []string{"gitdir:/home/you/src/", `gitdir/i:C:/Users/you/My "Repos"/`},
	include:    "/home/you/.local/state/devtrack/git/config",
}

func TestBlockRenderGolden(t *testing.T) {
	got, err := withBlock([]byte("[user]\n\tname = You\n"), true, testBlock)
	require.NoError(t, err)
	fixtures.AssertHooks(t, "gitconfig.golden", got)
}

func TestWithoutBlockRestoresContent(t *testing.T) {
	tests := map[string]struct {
		before  string
		existed bool
	}{
		"missing file":        {before: "", existed: false},
		"empty file":          {before: "", existed: true},
		"trailing newline":    {before: "[user]\n\tname = You\n", existed: true},
		"no trailing newline": {before: "[user]\n\tname = You", existed: true},
		"CRLF":                {before: "[user]\r\n\tname = You\r\n", existed: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			added, err := withBlock([]byte(tt.before), tt.existed, testBlock)
			require.NoError(t, err)
			assert.Contains(t, string(added), "[includeIf \"gitdir:/home/you/src/\"]\n")

			again, err := withBlock(added, true, testBlock)
			require.NoError(t, err)
			assert.Equal(t, string(added), string(again), "adding twice changes nothing")

			got, remove, err := withoutBlock(added)
			require.NoError(t, err)
			assert.Equal(t, tt.before, string(got))
			assert.Equal(t, !tt.existed, remove)
		})
	}
}

func TestWithBlockReplacesInPlace(t *testing.T) {
	added, err := withBlock([]byte("[user]\n\tname = You"), true, testBlock)
	require.NoError(t, err)
	added = append(added, "[core]\n\teditor = vi\n"...)

	moved := testBlock
	moved.include = "/opt/devtrack/git/config"
	got, err := withBlock(added, true, moved)
	require.NoError(t, err)
	assert.Contains(t, string(got), "path = \"/opt/devtrack/git/config\"\n# devtrack:end\n[core]\n")

	out, remove, err := withoutBlock(got)
	require.NoError(t, err)
	assert.False(t, remove)
	assert.Equal(t, "[user]\n\tname = You[core]\n\teditor = vi\n", string(out),
		"text appended after the block is kept; only the block and its added newline go")
}

func TestWithoutBlockKeepsCreatedFileWithOtherContent(t *testing.T) {
	added, err := withBlock(nil, false, testBlock)
	require.NoError(t, err)
	out, remove, err := withoutBlock(append(added, "[user]\n\tname = You\n"...))
	require.NoError(t, err)
	assert.False(t, remove)
	assert.Equal(t, "[user]\n\tname = You\n", string(out))
}

func TestFindBlockRejectsUnterminatedBlock(t *testing.T) {
	_, _, err := withoutBlock([]byte("# devtrack:begin\n[includeIf \"gitdir:/x/\"]\n"))
	assert.ErrorContains(t, err, "without \"# devtrack:end\"")
	_, err = withBlock([]byte("# devtrack:begin\n"), true, testBlock)
	assert.Error(t, err)
}

func TestFindBlockIgnoresMarkerInsideLine(t *testing.T) {
	content := []byte("[alias]\n\tx = !echo # devtrack:begin\n")
	_, found, err := findBlock(content)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestEditFileKeepsModeAndRemovesLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(path, []byte("a\n"), 0o600))

	require.NoError(t, editFile(path, func(old []byte, existed bool) ([]byte, bool, error) {
		assert.True(t, existed)
		return append(old, "b\n"...), false, nil
	}))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "a\nb\n", string(got))
	assert.NoFileExists(t, path+".lock")
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestEditFileRemovesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(path, nil, 0o644))
	require.NoError(t, editFile(path, func([]byte, bool) ([]byte, bool, error) { return nil, true, nil }))
	assert.NoFileExists(t, path)
}

func TestEditFileDoesNotCreateEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, editFile(path, func(old []byte, existed bool) ([]byte, bool, error) {
		assert.False(t, existed)
		return old, false, nil
	}))
	assert.NoFileExists(t, path)
}

func TestEditFileRefusesWhenLocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(path+".lock", nil, 0o644))
	err := editFile(path, func(old []byte, _ bool) ([]byte, bool, error) { return old, false, nil })
	assert.ErrorContains(t, err, "another git process")
	assert.FileExists(t, path+".lock", "a lock it did not take is left alone")
}

func TestEditFileFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles-gitconfig")
	link := filepath.Join(dir, ".gitconfig")
	require.NoError(t, os.WriteFile(target, []byte("a\n"), 0o644))
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	require.NoError(t, editFile(link, func(old []byte, _ bool) ([]byte, bool, error) {
		return append(old, "b\n"...), false, nil
	}))
	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "the link stays a link")
	got, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "a\nb\n", string(got))
}

func TestQuoting(t *testing.T) {
	assert.Equal(t, `gitdir:/a \"b\" \\c/`, escapeSubsection(`gitdir:/a "b" \c/`))
	assert.Equal(t, `"/a \"b\" \\c"`, quoteValue(`/a "b" \c`))
}
