package openai

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/llm"
)

func TestBuildMakesAnOpenAILLM(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_OPENAI_KEY", "sk-example")
	s := config.Section{"provider": "openai", "api_key": "env:DEVTRACK_TEST_OPENAI_KEY"}

	got, err := plugin.Build[llm.LLM](config.KindLLM, s)
	require.NoError(t, err)
	o, ok := got.(*LLM)
	require.True(t, ok)
	assert.Equal(t, "https://api.openai.com/v1", o.api)
	assert.Equal(t, "gpt-4o-mini", o.model)
	assert.Equal(t, "sk-example", o.key)
	assert.Equal(t, llm.Timeout, o.client.Timeout)
}
