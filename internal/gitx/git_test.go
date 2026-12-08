package gitx

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

func TestRunReturnsTrimmedOutput(t *testing.T) {
	fixtures.IsolateGit(t)
	out, err := Run(context.Background(), strings.NewReader("[a]\n\tb = c\n"), "config", "--file", "-", "--list")
	require.NoError(t, err)
	assert.Equal(t, "a.b=c", out)
}

func TestRunReportsStderr(t *testing.T) {
	fixtures.IsolateGit(t)
	_, err := Run(context.Background(), nil, "no-such-command")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "git no-such-command: ")
	assert.Contains(t, err.Error(), "no-such-command")
}

func TestRunReportsTheContextWhenStopped(t *testing.T) {
	fixtures.IsolateGit(t)
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = r.Close(); _ = w.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err = Run(ctx, r, "hash-object", "--stdin")
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), "git hash-object --stdin: ")
}

func TestLinesHandsOnEachLine(t *testing.T) {
	fixtures.IsolateGit(t)
	var got []string
	err := Lines(context.Background(), func(line string) bool {
		got = append(got, line)
		return true
	}, "-c", "a.b=c", "-c", "a.d=e", "config", "--get-regexp", "^a[.]")
	require.NoError(t, err)
	assert.Equal(t, []string{"a.b c", "a.d e"}, got)
}

func TestLinesStopsWhenAskedTo(t *testing.T) {
	fixtures.IsolateGit(t)
	dir := t.TempDir()
	fixtures.Git(t, dir, "init", "-q")
	for range 3 {
		fixtures.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "x")
	}
	n := 0
	err := Lines(context.Background(), func(string) bool {
		n++
		return false
	}, "-C", dir, "log", "--format=%H")
	require.NoError(t, err)
	assert.Equal(t, 1, n)
}

func TestLinesReportsGitsError(t *testing.T) {
	fixtures.IsolateGit(t)
	err := Lines(context.Background(), func(string) bool { return true }, "-C", t.TempDir(), "log")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
}

func TestLinesReportsTheContextWhenStopped(t *testing.T) {
	fixtures.IsolateGit(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Lines(ctx, func(string) bool { return true }, "version")
	assert.ErrorIs(t, err, context.Canceled)
}

func TestConfigText(t *testing.T) {
	fixtures.IsolateGit(t)
	ctx := context.Background()
	text := []byte("[core]\n\thooksPath = /a\n\thooksPath = ~/b\n")
	got, ok, err := ConfigText(ctx, text, "core.hooksPath")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "~/b", got, "the last value wins")

	_, ok, err = ConfigText(ctx, text, "core.editor")
	require.NoError(t, err)
	assert.False(t, ok)

	_, ok, err = ConfigText(ctx, nil, "core.hooksPath")
	require.NoError(t, err)
	assert.False(t, ok)

	_, _, err = ConfigText(ctx, []byte("[core\n"), "core.hooksPath")
	assert.Error(t, err)
}

func TestVersion(t *testing.T) {
	fixtures.IsolateGit(t)
	v, err := Version(context.Background())
	require.NoError(t, err)
	assert.Regexp(t, `^[0-9]+\.[0-9]+`, v)
}

func TestVersionAtLeast(t *testing.T) {
	tests := map[string]bool{
		"2.13.0":           true,
		"2.13":             true,
		"2.47.1.windows.1": true,
		"3.0.0":            true,
		"2.12.5":           false,
		"1.99.0":           false,
	}
	for v, want := range tests {
		got, err := VersionAtLeast(v, 2, 13)
		require.NoError(t, err, v)
		assert.Equal(t, want, got, v)
	}
	_, err := VersionAtLeast("unknown", 2, 13)
	assert.EqualError(t, err, `unrecognised Git version "unknown"`)
}

func TestSystemConfigIsUnsetWhenDisabled(t *testing.T) {
	fixtures.IsolateGit(t)
	require.Equal(t, "1", os.Getenv("GIT_CONFIG_NOSYSTEM"))
	_, ok, err := SystemConfig(context.Background(), "core.hooksPath")
	require.NoError(t, err)
	assert.False(t, ok)
}
