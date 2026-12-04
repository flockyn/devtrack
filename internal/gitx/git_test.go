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

func TestSystemConfigIsUnsetWhenDisabled(t *testing.T) {
	fixtures.IsolateGit(t)
	require.Equal(t, "1", os.Getenv("GIT_CONFIG_NOSYSTEM"))
	_, ok, err := SystemConfig(context.Background(), "core.hooksPath")
	require.NoError(t, err)
	assert.False(t, ok)
}
