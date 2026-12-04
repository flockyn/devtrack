package hooks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// touch creates the file or, with a trailing slash, the directory at path.
func touch(t *testing.T, path string) {
	t.Helper()
	if path[len(path)-1] == '/' {
		require.NoError(t, os.MkdirAll(filepath.FromSlash(path), 0o755))
		return
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.FromSlash(path)), 0o755))
	require.NoError(t, os.WriteFile(filepath.FromSlash(path), nil, 0o644))
}

func TestDetect(t *testing.T) {
	root := t.TempDir()
	r := filepath.ToSlash(root)
	touch(t, r+"/web/.git/")
	touch(t, r+"/web/.husky/")
	touch(t, r+"/api/.git/")
	touch(t, r+"/api/lefthook.yml")
	touch(t, r+"/api/.pre-commit-config.yaml")
	touch(t, r+"/group/tool/.git") // a worktree or submodule: .git is a file
	touch(t, r+"/group/tool/.lefthook.yaml")
	touch(t, r+"/plain/.git/")   // no hook manager
	touch(t, r+"/api/sub/.git/") // inside a repository: not scanned
	touch(t, r+"/api/sub/.husky/")
	touch(t, r+"/node_modules/dep/.git/")
	touch(t, r+"/node_modules/dep/.husky/")
	touch(t, r+"/a/b/c/d/e/f/deep/.git/") // deeper than maxScanDepth
	touch(t, r+"/a/b/c/d/e/f/deep/.husky/")

	got := map[string][]string{}
	for _, f := range Detect([]string{root, filepath.Join(root, "missing")}) {
		rel, err := filepath.Rel(root, f.Repo)
		require.NoError(t, err)
		got[filepath.ToSlash(rel)] = append(got[filepath.ToSlash(rel)], f.Manager.Name)
	}
	assert.Equal(t, map[string][]string{
		"web":        {"husky"},
		"api":        {"lefthook", "pre-commit"},
		"group/tool": {"lefthook"},
	}, got)
}

func TestManagersHaveNotes(t *testing.T) {
	for _, m := range Managers {
		assert.NotEmpty(t, m.Name)
		assert.NotEmpty(t, m.Markers, m.Name)
		assert.NotEmpty(t, m.Note, m.Name)
	}
}

func TestDepth(t *testing.T) {
	root := filepath.FromSlash("/r")
	assert.Equal(t, 0, depth(root, root))
	assert.Equal(t, 1, depth(root, filepath.FromSlash("/r/a")))
	assert.Equal(t, 3, depth(root, filepath.FromSlash("/r/a/b/c")))
}
