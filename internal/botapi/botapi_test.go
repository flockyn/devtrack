package botapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewCallsTelegramsAPIByDefault(t *testing.T) {
	assert.Equal(t, "https://api.telegram.org/bot123456:test-token", New("123456:test-token", "").api)
	assert.Equal(t, "http://localhost:8081/bot123456:test-token", New("123456:test-token", "http://localhost:8081/").api)
}
