package hooks

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

func TestShimGolden(t *testing.T) {
	for _, name := range []string{"pre-commit", "post-commit", "pre-push", "post-rewrite", "push-to-checkout"} {
		t.Run(name, func(t *testing.T) {
			got, err := Shim(name, "/usr/local/bin/devtrack", "")
			require.NoError(t, err)
			fixtures.AssertHooks(t, name+".golden.sh", got)
		})
	}
}

func TestShimPassesThroughToPreviousHooksPath(t *testing.T) {
	got, err := Shim("pre-commit", "/usr/local/bin/devtrack", filepath.FromSlash("C:/Users/you/git hooks"))
	require.NoError(t, err)
	assert.Contains(t, string(got), "previous='C:/Users/you/git hooks'\n")
	assert.NotContains(t, string(got), "devtrack=", "pass-through hooks do not call devtrack")
}

func TestShimQuotesBinaryPath(t *testing.T) {
	got, err := Shim("post-commit", filepath.FromSlash("C:/Program Files/it's/devtrack.exe"), "")
	require.NoError(t, err)
	assert.Contains(t, string(got), `devtrack='C:/Program Files/it'\''s/devtrack.exe'`+"\n")
}

func TestShimHasNoCarriageReturns(t *testing.T) {
	for _, name := range Names {
		got, err := Shim(name, "/bin/devtrack", "")
		require.NoError(t, err)
		assert.NotContains(t, string(got), "\r", name)
		assert.Equal(t, "#!/bin/sh\n", string(got[:10]), name)
	}
}

func TestShellQuote(t *testing.T) {
	assert.Equal(t, "''", shellQuote(""))
	assert.Equal(t, "'a b'", shellQuote("a b"))
	assert.Equal(t, `'it'\''s'`, shellQuote("it's"))
}
