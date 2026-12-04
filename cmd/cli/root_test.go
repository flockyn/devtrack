package cli

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/pipeline"
)

func run(t testing.TB, version string, args ...string) (string, error) {
	t.Helper()
	cmd := NewRootCmd(version)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestRootVersion(t *testing.T) {
	out, err := run(t, "1.2.3", "--version")
	require.NoError(t, err)
	assert.Equal(t, "devtrack version 1.2.3\n", out)
}

func TestRootVersionDefaultsToDev(t *testing.T) {
	out, err := run(t, "dev", "--version")
	require.NoError(t, err)
	assert.Equal(t, "devtrack version dev\n", out)
}

func TestRootWithoutArgumentsPrintsHelp(t *testing.T) {
	out, err := run(t, "dev")
	require.NoError(t, err)
	assert.Contains(t, out, "Usage:")
	assert.Contains(t, out, "devtrack [flags]")
}

func TestRootRejectsUnknownArguments(t *testing.T) {
	_, err := run(t, "dev", "nope")
	assert.Error(t, err)
}

func TestExitCodeTellsPartialFromTotalFailure(t *testing.T) {
	assert.Equal(t, 0, exitCode(nil))
	assert.Equal(t, 1, exitCode(errors.New("push: remote rejected")))
	assert.Equal(t, 2, exitCode(fmt.Errorf("%w: lookup: 401 Unauthorized", pipeline.ErrPartial)))
}
