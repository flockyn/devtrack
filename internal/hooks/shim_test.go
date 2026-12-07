package hooks

import (
	"path/filepath"
	"strings"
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

func TestShimCallsDevtrackHookOnlyForRecordedOperations(t *testing.T) {
	for _, name := range []string{"post-commit", "post-merge", "post-rewrite", "pre-push"} {
		got, err := Shim(name, "/usr/local/bin/devtrack", "")
		require.NoError(t, err)
		assert.Contains(t, string(got), `"$devtrack" hook "$hook"`, name)
	}
	got, err := Shim("post-checkout", "/usr/local/bin/devtrack", "")
	require.NoError(t, err)
	assert.NotContains(t, string(got), `"$devtrack" hook`, "post-checkout only passes through")
	assert.Contains(t, string(got), `exec "$dir/$hook" "$@"`)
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

func TestParseShim(t *testing.T) {
	shim := func(binary string) string {
		got, err := Shim("post-commit", binary, "")
		require.NoError(t, err)
		return string(got)
	}
	passThrough, err := Shim("pre-commit", "/usr/local/bin/devtrack", "/etc/git/hooks")
	require.NoError(t, err)

	for _, tc := range []struct {
		name, shim, want string
		ok               bool
	}{
		{"normal", shim("/usr/local/bin/devtrack"), "/usr/local/bin/devtrack", true},
		{"single quote", shim("/opt/it's/devtrack"), "/opt/it's/devtrack", true},
		{"spaces", shim("C:/Program Files/dev track/devtrack.exe"), "C:/Program Files/dev track/devtrack.exe", true},
		{"crlf", strings.ReplaceAll(shim("C:/Program Files/it's/devtrack.exe"), "\n", "\r\n"), "C:/Program Files/it's/devtrack.exe", true},
		{"foreign hook", "#!/bin/sh\nexec lint-staged\n", "", false},
		{"pass-through shim", string(passThrough), "", false},
		{"empty", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseShim([]byte(tc.shim))
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestShellUnquote(t *testing.T) {
	for _, s := range []string{
		"/usr/local/bin/devtrack",
		"C:/Program Files/devtrack.exe",
		"it's",
		"'it's' 'quoted''",
		"$HOME/$(devtrack)",
		`C:\Users\you\devtrack.exe`,
		"",
	} {
		assert.Equal(t, s, shellUnquote(shellQuote(s)), s)
	}
}
