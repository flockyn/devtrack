package webhook_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/flockyn/devtrack/internal/webhook"
)

func TestSignIsTheHexHMACSHA256OfTheBody(t *testing.T) {
	got := webhook.Sign("key", []byte("The quick brown fox jumps over the lazy dog"))

	assert.Equal(t, "sha256=f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8", got)
}
