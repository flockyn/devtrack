package host

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/flockyn/devtrack/internal/config"
)

func TestUnverifiedOnlyWhenSSLVerifyIsFalse(t *testing.T) {
	assert.False(t, Unverified(config.Section{}))
	assert.False(t, Unverified(config.Section{"ssl_verify": true}))
	assert.True(t, Unverified(config.Section{"ssl_verify": false}))
}

func TestClientKeepsTheDefaultTransportWhenVerifying(t *testing.T) {
	c := Client(config.Section{}, 5)
	assert.Nil(t, c.Transport)
	assert.EqualValues(t, 5, c.Timeout)
}
