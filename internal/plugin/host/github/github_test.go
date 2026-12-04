package github

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/host"
)

func TestBuildMakesAGitHubHost(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_GITHUB_TOKEN", "ghp_example")
	s := config.Section{"type": "github", "token": "env:DEVTRACK_TEST_GITHUB_TOKEN"}

	h, err := plugin.Build[host.Host](config.KindHost, s)
	require.NoError(t, err)
	gh, ok := h.(*Host)
	require.True(t, ok)
	assert.Equal(t, "github.com", gh.base.Hostname())
	assert.Equal(t, "https://api.github.com", gh.api)
	assert.Equal(t, "ghp_example", gh.token)
	assert.Positive(t, gh.client.Timeout)
}

func TestBuildMakesAGitHubEnterpriseHost(t *testing.T) {
	s := config.Section{"type": "github", "url": "https://github.example.com/", "token": "ghp_example"}

	h, err := plugin.Build[host.Host](config.KindHost, s)
	require.NoError(t, err)
	gh, ok := h.(*Host)
	require.True(t, ok)
	assert.Equal(t, "github.example.com", gh.base.Hostname())
	assert.Equal(t, "https://github.example.com/api/v3", gh.api)
}

func TestBuildFailsWithoutTheToken(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_GITHUB_TOKEN", "")
	s := config.Section{"type": "github", "token": "env:DEVTRACK_TEST_GITHUB_TOKEN"}

	_, err := plugin.Build[host.Host](config.KindHost, s)
	assert.EqualError(t, err, "github token: environment variable DEVTRACK_TEST_GITHUB_TOKEN is not set")
}

func TestSpecIsTheBuiltinOne(t *testing.T) {
	spec, ok := config.Lookup(config.KindHost, "github")
	require.True(t, ok)
	assert.Equal(t, map[string]config.ValueType{
		"url": config.TypeURL, "token": config.TypeSecret, "requires_vpn": config.TypeBool,
	}, spec.Keys)
	assert.Equal(t, []string{"token"}, spec.Required)
}
