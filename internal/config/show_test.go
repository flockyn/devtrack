package config

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

var fixtureSecrets = []string{
	"repo-password-1", "glpat-secret-token-2", "sk-ant-secret-key-3", "webhook-secret-4",
	"telegram-secret-5", "gdrive-secret-6",
}

func parseFixture(t *testing.T, name string) *Config {
	t.Helper()
	cfg, err := Parse("config", fixtures.Config(t, name))
	require.NoError(t, err)
	return cfg
}

func TestShowMasksSecrets(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, parseFixture(t, "secrets.input.toml").Show(&out))
	fixtures.AssertConfig(t, "secrets_show.golden.toml", out.Bytes())
	for _, secret := range fixtureSecrets {
		assert.NotContains(t, out.String(), secret)
	}
	assert.Contains(t, out.String(), "env:GITHUB_TOKEN")
}

func TestShowOutputParses(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, parseFixture(t, "secrets.input.toml").Show(&out))
	_, err := Parse("show", out.Bytes())
	assert.NoError(t, err)
}

func TestMaskedLeavesOriginalUntouched(t *testing.T) {
	cfg := parseFixture(t, "secrets.input.toml")
	m := cfg.Masked()
	assert.Equal(t, Secret(Mask), m.Pipeline.Remote.Secret)
	assert.Equal(t, Mask, m.LLM.String("api_key"))
	assert.Equal(t, Secret("webhook-secret-4"), cfg.Pipeline.Remote.Secret)
	assert.Equal(t, "sk-ant-secret-key-3", cfg.LLM.String("api_key"))
}

func TestMaskSectionWithoutSpecMasksEveryString(t *testing.T) {
	s := Section{"type": "unregistered", "token": "abc", "count": int64(2)}
	assert.Equal(t, Section{"type": "unregistered", "token": Mask, "count": int64(2)}, maskSection(KindOutput, s))
	assert.Nil(t, maskSection(KindOutput, nil))
	assert.Nil(t, maskSections(KindOutput, nil))
}

func TestCheckSecretsReportsUnsetVariables(t *testing.T) {
	cfg := parseFixture(t, "secrets.input.toml")
	env := map[string]string{}
	lookup := lookupFrom(env)

	err := cfg.CheckSecrets(lookup)
	assert.EqualError(t, err, "config:16: hosts[1].token: environment variable GITHUB_TOKEN is not set")

	env["GITHUB_TOKEN"] = "set"
	assert.NoError(t, cfg.CheckSecrets(lookup))
}
