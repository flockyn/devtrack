package ollama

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

func TestBuildMakesAnOllamaLLM(t *testing.T) {
	got, err := plugin.Build[llm.LLM](config.KindLLM, config.Section{"provider": "ollama"})
	require.NoError(t, err)
	o, ok := got.(*LLM)
	require.True(t, ok)
	assert.Equal(t, "http://localhost:11434", o.api)
	assert.Equal(t, "llama3.2", o.model)
	assert.Equal(t, llm.Timeout, o.client.Timeout)
}

func TestCompleteReturnsTheTextOfARecordedReply(t *testing.T) {
	var got struct {
		Model    string `json:"model"`
		Stream   *bool  `json:"stream"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
		Options struct {
			NumPredict int `json:"num_predict"`
		} `json:"options"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/chat", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixtures.Ollama(t, "chat.json"))
	}))
	t.Cleanup(srv.Close)
	o, err := New(config.Section{"provider": "ollama", "model": "llama-example", "base_url": srv.URL + "/"})
	require.NoError(t, err)

	text, err := o.Complete(context.Background(), "Write the day's section.", "Events of the day")
	require.NoError(t, err)
	assert.Equal(t, "- Fixed the login redirect in app (!42, merged).\n"+
		"- Started the export job in api; the pipeline is still running.", text)
	assert.Equal(t, "llama-example", got.Model)
	require.NotNil(t, got.Stream)
	assert.False(t, *got.Stream)
	assert.Equal(t, llm.MaxTokens, got.Options.NumPredict)
	require.Len(t, got.Messages, 2)
	assert.Equal(t, "system", got.Messages[0].Role)
	assert.Equal(t, "Write the day's section.", got.Messages[0].Content)
	assert.Equal(t, "user", got.Messages[1].Role)
	assert.Equal(t, "Events of the day", got.Messages[1].Content)
}

func TestCompleteFailsWithTheMessageOfAnErrorReply(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(fixtures.Ollama(t, "error.json"))
	}))
	t.Cleanup(srv.Close)
	o, err := New(config.Section{"provider": "ollama", "model": "llama-missing", "base_url": srv.URL})
	require.NoError(t, err)

	_, err = o.Complete(context.Background(), "system", "prompt")
	assert.EqualError(t, err, `ollama: 404 Not Found: model "llama-missing" not found, try pulling it first`)
}

func TestDefaultsAreTheOnesConfigShows(t *testing.T) {
	spec, ok := config.Lookup(config.KindLLM, "ollama")
	require.True(t, ok)
	assert.Equal(t, DefaultModel, spec.Defaults["model"])
	assert.Equal(t, DefaultBaseURL, spec.Defaults["base_url"])
}
