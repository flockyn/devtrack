package cli

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

// fakeTerminal makes the root command see a terminal on stdout and records
// whether it opened the TUI instead of running it.
func fakeTerminal(t *testing.T, terminal bool) *bool {
	t.Helper()
	opened := false
	oldTerm, oldOpen := stdoutIsTerminal, openTUI
	t.Cleanup(func() { stdoutIsTerminal, openTUI = oldTerm, oldOpen })
	stdoutIsTerminal = func(any) bool { return terminal }
	openTUI = func(*cobra.Command, string) error { opened = true; return nil }
	return &opened
}

func TestRootOpensTheTUIOnATerminal(t *testing.T) {
	opened := fakeTerminal(t, true)
	out, err := run(t, "dev")
	assert.NoError(t, err)
	assert.True(t, *opened)
	assert.Empty(t, out)
}

func TestRootPrintsHelpWithNoTUIOrWithoutATerminal(t *testing.T) {
	opened := fakeTerminal(t, true)
	out, err := run(t, "dev", "--no-tui")
	assert.NoError(t, err)
	assert.False(t, *opened)
	assert.Contains(t, out, "Usage:")

	opened = fakeTerminal(t, false)
	out, err = run(t, "dev")
	assert.NoError(t, err)
	assert.False(t, *opened)
	assert.Contains(t, out, "Usage:")
}
