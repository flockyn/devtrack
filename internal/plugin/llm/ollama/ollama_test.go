package ollama

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/llm"
)

func TestBuildMakesAnOllamaLLM(t *testing.T) {
	got, err := plugin.Build[llm.LLM](config.KindLLM, config.Section{"provider": "ollama"})
	require.NoError(t, err)
	o, ok := got.(*LLM)
	require.True(t, ok)
	assert.Equal(t, "http://localhost:11434", o.api)
	assert.Equal(t, "llama3.2", o.model)
	assert.Equal(t, llm.Timeout, o.client.Timeout)
}
