package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform"
)

// writeConfig writes content as a private config file at path.
func writeConfig(t testing.TB, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	require.NoError(t, platform.FixPrivateFile(path))
}

const secretConfig = `version = 1
[[hosts]]
type  = "github"
token = "ghp_literal_secret"

[llm]
provider = "anthropic"
api_key  = "env:DEVTRACK_TEST_LLM_KEY"
`

func TestConfigValidateAcceptsValidFile(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, secretConfig)
	t.Setenv("DEVTRACK_TEST_LLM_KEY", "set")

	out, err := run(t, "dev", "config", "validate")
	require.NoError(t, err)
	assert.Equal(t, path+" is valid\n", out)
}

func TestConfigValidateReportsUnsetSecretVariable(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, secretConfig)
	t.Setenv("DEVTRACK_TEST_LLM_KEY", "")

	_, err := run(t, "dev", "config", "validate")
	assert.EqualError(t, err, path+":8: llm.api_key: environment variable DEVTRACK_TEST_LLM_KEY is not set")
}

func TestConfigValidateNamesUnknownKey(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, "version = 1\n[schedule]\ntimes = \"17:00\"\n")

	_, err := run(t, "dev", "config", "validate")
	assert.EqualError(t, err, path+":3: schedule.times: unknown key")
}

func TestConfigValidateRejectsUnknownPlugin(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, "version = 1\n[[hosts]]\ntype = \"nope\"\n")

	_, err := run(t, "dev", "config", "validate")
	assert.EqualError(t, err, path+`:3: hosts[0].type: unknown type "nope"; one of: github, gitlab`)
}

func TestConfigValidateUsesConfigFlag(t *testing.T) {
	useHome(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	writeConfig(t, path, "version = 1\n")

	out, err := run(t, "dev", "config", "validate", "--config", path)
	require.NoError(t, err)
	assert.Contains(t, out, "config.toml is valid")
}

func TestConfigCommandsPointToInitWhenMissing(t *testing.T) {
	path := useHome(t)
	for _, sub := range []string{"validate", "show"} {
		_, err := run(t, "dev", "config", sub)
		assert.EqualError(t, err, "no config file at "+path+"; run \"devtrack init\" to create one", sub)
	}
}

func TestConfigShowMasksSecrets(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, secretConfig)

	out, err := run(t, "dev", "config", "show")
	require.NoError(t, err)
	assert.NotContains(t, out, "ghp_literal_secret")
	assert.Contains(t, out, "# "+path+" (secrets masked)\n")
	assert.Contains(t, out, "token = '********'")
	assert.Contains(t, out, "api_key = 'env:DEVTRACK_TEST_LLM_KEY'")
}

func TestConfigShowRejectsInvalidFile(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, "version = 3\n")

	out, err := run(t, "dev", "config", "show")
	assert.EqualError(t, err, path+":1: version: config version 3 is newer than this devtrack reads (1); update devtrack")
	assert.Empty(t, out)
}

// fakeSettings makes the root command see a terminal on stdout or not, and
// records whether config edit opened Settings instead of running it.
func fakeSettings(t *testing.T, terminal bool) *bool {
	t.Helper()
	opened := false
	oldTerm, oldOpen := stdoutIsTerminal, openSettings
	t.Cleanup(func() { stdoutIsTerminal, openSettings = oldTerm, oldOpen })
	stdoutIsTerminal = func(any) bool { return terminal }
	openSettings = func(*cobra.Command) error { opened = true; return nil }
	return &opened
}

func TestConfigEditOpensSettingsOnATerminal(t *testing.T) {
	opened := fakeSettings(t, true)
	_, err := run(t, "dev", "config", "edit")
	require.NoError(t, err)
	assert.True(t, *opened)
}

func TestConfigEditNeedsATerminal(t *testing.T) {
	opened := fakeSettings(t, false)
	_, err := run(t, "dev", "config", "edit")
	assert.ErrorContains(t, err, "config edit needs a terminal")
	assert.False(t, *opened)
}

func TestConfigEditPointsToInitWhenTheFileIsMissing(t *testing.T) {
	useHome(t)
	stdoutIsTerminal = func(any) bool { return true }
	t.Cleanup(func() { stdoutIsTerminal = isTerminal })
	_, err := run(t, "dev", "config", "edit")
	assert.ErrorContains(t, err, `run "devtrack init" to create one`)
}
