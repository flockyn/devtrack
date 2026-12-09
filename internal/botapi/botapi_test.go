package botapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
)

func TestNewCallsTelegramsAPIByDefault(t *testing.T) {
	assert.Equal(t, "https://api.telegram.org/bot123456:test-token", New("123456:test-token", "").api)
	assert.Equal(t, "http://localhost:8081/bot123456:test-token", New("123456:test-token", "http://localhost:8081/").api)
}

func TestDefaultBaseURLIsTheOneConfigShows(t *testing.T) {
	spec, ok := config.Lookup(config.KindOutput, "telegram")
	require.True(t, ok)
	assert.Equal(t, DefaultBaseURL, spec.Defaults["base_url"])
}
