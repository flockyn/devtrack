package cli

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/test/fixtures"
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

// surface lists cmd and its subcommands as "devtrack <path> <args>", each
// followed by its own flags as "devtrack <path> --<name> [-<short>] <type>".
func surface(cmd *cobra.Command) []string {
	lines := []string{strings.TrimSpace(cmd.CommandPath() + " " + strings.TrimSpace(strings.TrimPrefix(cmd.Use, cmd.Name())))}
	cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
		line := cmd.CommandPath() + " --" + f.Name
		if f.Shorthand != "" {
			line += " -" + f.Shorthand
		}
		lines = append(lines, line+" "+f.Value.Type())
	})
	cmd.PersistentFlags().VisitAll(func(f *pflag.Flag) {
		lines = append(lines, cmd.CommandPath()+" --"+f.Name+" (persistent) "+f.Value.Type())
	})
	for _, sub := range cmd.Commands() {
		lines = append(lines, surface(sub)...)
	}
	return lines
}

func TestVersion1CommandsAndFlagsStay(t *testing.T) {
	got := surface(NewRootCmd("dev"))
	for line := range strings.Lines(string(fixtures.V1(t, "cli.txt"))) {
		assert.Contains(t, got, strings.TrimSuffix(line, "\n"))
	}
}
