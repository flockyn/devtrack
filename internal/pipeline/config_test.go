package pipeline_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/plugin/host/github"
	"github.com/flockyn/devtrack/internal/plugin/host/gitlab"
)

func TestNewLookupBuildsTheConfiguredHosts(t *testing.T) {
	cfg := config.Default()
	cfg.Timezone = "Europe/Berlin"
	cfg.Schedule.WaitDeadline = "19:30"
	cfg.Hosts = []config.Section{
		{"type": "gitlab", "url": "https://gitlab.example.com", "token": "secret", "requires_vpn": true, "ssl_verify": false},
		{"type": "github", "token": "secret"},
	}
	zone, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)

	l, err := pipeline.NewLookup(&cfg, time.Date(2026, 3, 2, 17, 5, 0, 0, zone))

	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 3, 2, 19, 30, 0, 0, zone), l.Deadline)
	require.Len(t, l.Hosts, 2)
	assert.Equal(t, "https://gitlab.example.com", l.Hosts[0].Name)
	assert.Equal(t, "https://gitlab.example.com", l.Hosts[0].URL)
	assert.True(t, l.Hosts[0].VPN)
	assert.True(t, l.Hosts[0].Unverified)
	assert.IsType(t, &gitlab.Host{}, l.Hosts[0].Host)
	assert.Equal(t, "github", l.Hosts[1].Name)
	assert.False(t, l.Hosts[1].VPN)
	assert.False(t, l.Hosts[1].Unverified)
	assert.IsType(t, &github.Host{}, l.Hosts[1].Host)
}

func TestNewLookupRejectsAnUnbuildableHost(t *testing.T) {
	cfg := config.Default()
	cfg.Hosts = []config.Section{{"type": "gitlab", "url": "https://gitlab.example.com", "token": "env:DEVTRACK_PIPELINE_TEST_UNSET"}}

	_, err := pipeline.NewLookup(&cfg, time.Now())

	assert.ErrorContains(t, err, "gitlab token")
}
