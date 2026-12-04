package hooks

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// abs returns an absolute path for the slash-separated p on this OS.
func abs(p string) string {
	if runtime.GOOS == "windows" {
		return filepath.FromSlash("C:" + p)
	}
	return p
}

// slashAbs is abs with forward slashes, as Git config holds it.
func slashAbs(p string) string { return filepath.ToSlash(abs(p)) }

func TestCondition(t *testing.T) {
	home := abs("/home/you")
	tests := []struct {
		root     string
		foldCase bool
		want     string
	}{
		{root: abs("/src"), want: "gitdir:" + slashAbs("/src") + "/"},
		{root: abs("/src/"), want: "gitdir:" + slashAbs("/src") + "/"},
		{root: abs("/src"), foldCase: true, want: "gitdir/i:" + slashAbs("/src") + "/"},
		{root: "~/Repositories", want: "gitdir:" + slashAbs("/home/you/Repositories") + "/"},
		{root: "~", want: "gitdir:" + slashAbs("/home/you") + "/"},
		{root: abs("/x/a*b?[c]"), want: "gitdir:" + slashAbs("/x") + `/a\*b\?\[c]/`},
	}
	for _, tt := range tests {
		got, err := Condition(tt.root, home, tt.foldCase)
		require.NoError(t, err, tt.root)
		assert.Equal(t, tt.want, got, tt.root)
	}
}

func TestConditionRejects(t *testing.T) {
	_, err := Condition("src", abs("/home/you"), false)
	assert.ErrorContains(t, err, "not an absolute path")

	_, err = Condition("~/src", "", false)
	assert.ErrorContains(t, err, "home directory is unknown")

	_, err = Condition(abs("/a\nb"), "", false)
	assert.ErrorContains(t, err, "line break")
}

func TestConditionsDropDuplicates(t *testing.T) {
	got, err := Conditions([]string{abs("/src"), abs("/src/"), abs("/work")}, "", false)
	require.NoError(t, err)
	assert.Equal(t, []string{"gitdir:" + slashAbs("/src") + "/", "gitdir:" + slashAbs("/work") + "/"}, got)

	_, err = Conditions([]string{"relative"}, "", false)
	assert.Error(t, err)
}
