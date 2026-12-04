package collector

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScopeIdentityIgnoresCase(t *testing.T) {
	s := Scope{Identities: []string{"You@Example.com", "you@work.example.com"}}
	assert.True(t, s.Identity("you@example.com"))
	assert.True(t, s.Identity("YOU@WORK.EXAMPLE.COM"))
	assert.False(t, s.Identity("someone@example.com"))
	assert.False(t, s.Identity(""))
	assert.False(t, Scope{}.Identity("you@example.com"), "no identities records nothing")
}

// mkdirs creates each of rels under base and returns base.
func mkdirs(t *testing.T, base string, rels ...string) string {
	t.Helper()
	for _, rel := range rels {
		require.NoError(t, os.MkdirAll(filepath.Join(base, filepath.FromSlash(rel)), 0o755))
	}
	return base
}

func TestScopeRepoUnderRoots(t *testing.T) {
	home := mkdirs(t, t.TempDir(), "code/app", "code/team/api", "codex/app", "other/app")
	s := Scope{Roots: []string{"~/code"}, Home: home}
	tests := map[string]bool{
		"code":          true,
		"code/app":      true,
		"code/team/api": true,
		"codex/app":     false,
		"other/app":     false,
	}
	for rel, want := range tests {
		name, ok := s.Repo(filepath.Join(home, filepath.FromSlash(rel)))
		assert.Equal(t, want, ok, rel)
		if want {
			assert.Equal(t, filepath.Base(filepath.FromSlash(rel)), name, rel)
		}
	}
}

func TestScopeRepoSkipsExcluded(t *testing.T) {
	home := mkdirs(t, t.TempDir(), "code/app", "code/sandbox/try", "code/old/a", "code/team/vendor-x", "code/team/api")
	s := Scope{
		Roots:   []string{"~/code"},
		Exclude: []string{"~/code/sandbox/**", "~/code/old", "~/code/*/vendor-*"},
		Home:    home,
	}
	tests := map[string]bool{
		"code/app":           true,
		"code/team/api":      true,
		"code/sandbox/try":   false,
		"code/old/a":         false,
		"code/team/vendor-x": false,
	}
	for rel, want := range tests {
		_, ok := s.Repo(filepath.Join(home, filepath.FromSlash(rel)))
		assert.Equal(t, want, ok, rel)
	}
}

func TestScopeRepoUsesAlias(t *testing.T) {
	home := mkdirs(t, t.TempDir(), "code/shop-api", "code/web")
	s := Scope{
		Roots:   []string{filepath.Join(home, "code")},
		Aliases: map[string]string{"~/code/shop-api": "shop", "~/elsewhere": "x"},
		Home:    home,
	}
	name, ok := s.Repo(filepath.Join(home, "code", "shop-api"))
	assert.True(t, ok)
	assert.Equal(t, "shop", name)
	name, _ = s.Repo(filepath.Join(home, "code", "web"))
	assert.Equal(t, "web", name)
}

func TestScopeRepoFoldsCase(t *testing.T) {
	home := mkdirs(t, t.TempDir(), "code/app")
	dir := filepath.Join(home, "code", "app")
	upper := strings.ToUpper(filepath.Join(home, "code"))

	_, ok := Scope{Roots: []string{upper}, FoldCase: true}.Repo(dir)
	assert.True(t, ok)
	name, ok := Scope{Roots: []string{upper}, Aliases: map[string]string{strings.ToUpper(dir): "App"}, FoldCase: true}.Repo(dir)
	assert.True(t, ok)
	assert.Equal(t, "App", name)
}

func TestScopeRepoResolvesSymlinks(t *testing.T) {
	base := mkdirs(t, t.TempDir(), "real/app")
	link := filepath.Join(base, "link")
	if err := os.Symlink(filepath.Join(base, "real"), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	target, err := filepath.EvalSymlinks(filepath.Join(base, "real", "app"))
	require.NoError(t, err)

	name, ok := Scope{Roots: []string{link}, Aliases: map[string]string{filepath.Join(link, "app"): "a"}}.Repo(target)
	assert.True(t, ok)
	assert.Equal(t, "a", name)
	_, ok = Scope{Roots: []string{link}, Exclude: []string{filepath.Join(link, "*")}}.Repo(target)
	assert.False(t, ok)
}

func TestScopeRepoWithoutRoots(t *testing.T) {
	_, ok := Scope{}.Repo(t.TempDir())
	assert.False(t, ok)
}
