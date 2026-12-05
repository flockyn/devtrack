package anthropic

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/llm"
)

func TestBuildMakesAnAnthropicLLM(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_ANTHROPIC_KEY", "sk-ant-example")
	s := config.Section{"provider": "anthropic", "api_key": "env:DEVTRACK_TEST_ANTHROPIC_KEY"}

	got, err := plugin.Build[llm.LLM](config.KindLLM, s)
	require.NoError(t, err)
	a, ok := got.(*LLM)
	require.True(t, ok)
	assert.Equal(t, "https://api.anthropic.com", a.api)
	assert.Equal(t, "claude-sonnet-5-5", a.model)
	assert.Equal(t, "sk-ant-example", a.key)
	assert.Equal(t, llm.Timeout, a.client.Timeout)
}
