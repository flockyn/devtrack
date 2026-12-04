package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/host"
)

func TestBuildMakesAGitLabHost(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_GITLAB_TOKEN", "glpat-example")
	s := config.Section{"type": "gitlab", "url": "https://gitlab.example.com", "token": "env:DEVTRACK_TEST_GITLAB_TOKEN"}

	h, err := plugin.Build[host.Host](config.KindHost, s)
	require.NoError(t, err)
	gl, ok := h.(*Host)
	require.True(t, ok)
	assert.Equal(t, "https://gitlab.example.com", gl.base.String())
	assert.Equal(t, "glpat-example", gl.token)
	assert.Positive(t, gl.client.Timeout)
}

func TestBuildFailsWithoutTheToken(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_GITLAB_TOKEN", "")
	s := config.Section{"type": "gitlab", "url": "https://gitlab.example.com", "token": "env:DEVTRACK_TEST_GITLAB_TOKEN"}

	_, err := plugin.Build[host.Host](config.KindHost, s)
	assert.EqualError(t, err, "gitlab token: environment variable DEVTRACK_TEST_GITLAB_TOKEN is not set")
}

func TestSpecIsTheBuiltinOne(t *testing.T) {
	spec, ok := config.Lookup(config.KindHost, "gitlab")
	require.True(t, ok)
	assert.Equal(t, map[string]config.ValueType{
		"url": config.TypeURL, "token": config.TypeSecret, "requires_vpn": config.TypeBool,
	}, spec.Keys)
	assert.Equal(t, []string{"url", "token"}, spec.Required)
}
