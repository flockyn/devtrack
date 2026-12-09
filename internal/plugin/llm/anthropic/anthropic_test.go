package anthropic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/llm"
	"github.com/flockyn/devtrack/test/fixtures"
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

func TestCompleteReturnsTheTextOfARecordedReply(t *testing.T) {
	var got struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"max_tokens"`
		System    string `json:"system"`
		Messages  []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/messages", r.URL.Path)
		assert.Equal(t, "sk-ant-example", r.Header.Get("x-api-key"))
		assert.Equal(t, "2023-06-01", r.Header.Get("anthropic-version"))
		assert.Equal(t, "application/json", r.Header.Get("content-type"))
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixtures.Anthropic(t, "messages.json"))
	}))
	t.Cleanup(srv.Close)
	a, err := New(config.Section{
		"provider": "anthropic", "api_key": "sk-ant-example", "model": "claude-example", "base_url": srv.URL + "/",
	})
	require.NoError(t, err)

	text, err := a.Complete(context.Background(), "Write the day's section.", "Events of the day")
	require.NoError(t, err)
	assert.Equal(t, "- Fixed the login redirect in app (!42, merged).\n"+
		"- Started the export job in api; the pipeline is still running.", text)
	assert.Equal(t, "claude-example", got.Model)
	assert.Equal(t, llm.MaxTokens, got.MaxTokens)
	assert.Equal(t, "Write the day's section.", got.System)
	require.Len(t, got.Messages, 1)
	assert.Equal(t, "user", got.Messages[0].Role)
	assert.Equal(t, "Events of the day", got.Messages[0].Content)
}

func TestCompleteFailsWithTheMessageOfAnErrorReply(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write(fixtures.Anthropic(t, "error.json"))
	}))
	t.Cleanup(srv.Close)
	a, err := New(config.Section{"provider": "anthropic", "api_key": "sk-ant-wrong", "base_url": srv.URL})
	require.NoError(t, err)

	_, err = a.Complete(context.Background(), "system", "prompt")
	assert.EqualError(t, err, "anthropic: 401 Unauthorized: invalid x-api-key")
}

func TestDefaultsAreTheOnesConfigShows(t *testing.T) {
	spec, ok := config.Lookup(config.KindLLM, "anthropic")
	require.True(t, ok)
	assert.Equal(t, DefaultModel, spec.Defaults["model"])
	assert.Equal(t, DefaultBaseURL, spec.Defaults["base_url"])
}
