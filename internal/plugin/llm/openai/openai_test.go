package openai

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

func TestCompleteReturnsTheTextOfARecordedReply(t *testing.T) {
	var got struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"max_tokens"`
		Messages  []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer sk-example", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixtures.OpenAI(t, "chat_completions.json"))
	}))
	t.Cleanup(srv.Close)
	o, err := New(config.Section{
		"provider": "openai", "api_key": "sk-example", "model": "gpt-example", "base_url": srv.URL + "/v1/",
	})
	require.NoError(t, err)

	text, err := o.Complete(context.Background(), "Write the day's section.", "Events of the day")
	require.NoError(t, err)
	assert.Equal(t, "- Fixed the login redirect in app (!42, merged).\n"+
		"- Started the export job in api; the pipeline is still running.", text)
	assert.Equal(t, "gpt-example", got.Model)
	assert.Equal(t, llm.MaxTokens, got.MaxTokens)
	require.Len(t, got.Messages, 2)
	assert.Equal(t, "system", got.Messages[0].Role)
	assert.Equal(t, "Write the day's section.", got.Messages[0].Content)
	assert.Equal(t, "user", got.Messages[1].Role)
	assert.Equal(t, "Events of the day", got.Messages[1].Content)
}

func TestCompleteFailsWithTheMessageOfAnErrorReply(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write(fixtures.OpenAI(t, "error.json"))
	}))
	t.Cleanup(srv.Close)
	o, err := New(config.Section{"provider": "openai", "api_key": "sk-wrong", "base_url": srv.URL})
	require.NoError(t, err)

	_, err = o.Complete(context.Background(), "system", "prompt")
	assert.EqualError(t, err, "openai: 401 Unauthorized: Incorrect API key provided: sk-wrong. "+
		"You can find your API key at https://platform.openai.com/account/api-keys.")
}

func TestCompleteSendsNoAuthorizationWithoutAKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Values("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixtures.OpenAI(t, "chat_completions.json"))
	}))
	t.Cleanup(srv.Close)
	o, err := New(config.Section{"provider": "openai", "base_url": srv.URL})
	require.NoError(t, err)

	_, err = o.Complete(context.Background(), "system", "prompt")
	assert.NoError(t, err)
}

func TestCompleteFailsOnAReplyWithoutChoices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices": []}`))
	}))
	t.Cleanup(srv.Close)
	o, err := New(config.Section{"provider": "openai", "base_url": srv.URL})
	require.NoError(t, err)

	_, err = o.Complete(context.Background(), "system", "prompt")
	assert.EqualError(t, err, "openai: the reply has no choices")
}

func TestDefaultsAreTheOnesConfigShows(t *testing.T) {
	spec, ok := config.Lookup(config.KindLLM, "openai")
	require.True(t, ok)
	assert.Equal(t, DefaultModel, spec.Defaults["model"])
	assert.Equal(t, DefaultBaseURL, spec.Defaults["base_url"])
}
