package anthropic

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/llm"
)

// init registers the plugin under the built-in anthropic spec, so config
// validation stays the same.
func init() {
	spec, ok := config.Lookup(config.KindLLM, "anthropic")
	if !ok {
		panic("anthropic: no built-in config spec")
	}
	plugin.Register(config.KindLLM, "anthropic", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// The model and API URL when the [llm] section gives none.
const (
	DefaultModel   = "claude-sonnet-5-5"
	DefaultBaseURL = "https://api.anthropic.com"
)

// LLM completes prompts with a Claude model through the Messages API.
type LLM struct {
	api    string // base URL of the API
	model  string
	key    string
	client *http.Client
}

// New makes an LLM from a valid [llm] section, with the default model and
// API URL when it gives none.
func New(s config.Section) (*LLM, error) {
	key, err := s.Secret("api_key").Resolve()
	if err != nil {
		return nil, fmt.Errorf("anthropic api_key: %w", err)
	}
	return &LLM{
		api:    strings.TrimSuffix(cmp.Or(s.String("base_url"), DefaultBaseURL), "/"),
		model:  cmp.Or(s.String("model"), DefaultModel),
		key:    key,
		client: &http.Client{Timeout: llm.Timeout},
	}, nil
}

// message is one turn of a Messages API conversation.
type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// request is the body of a Messages API call.
type request struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	System    string    `json:"system"`
	Messages  []message `json:"messages"`
}

// reply holds the fields read from a Messages API response or error.
type reply struct {
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

// Complete returns the model's answer to prompt, following system: the text
// blocks of the reply joined together.
func (l *LLM) Complete(ctx context.Context, system, prompt string) (string, error) {
	body, err := json.Marshal(request{
		Model: l.model, MaxTokens: llm.MaxTokens, System: system,
		Messages: []message{{Role: "user", Content: prompt}},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.api+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("x-api-key", l.key)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")
	resp, err := l.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("anthropic: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var r reply
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", fmt.Errorf("anthropic: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("anthropic: %s: %s", resp.Status, r.Error.Message)
	}
	var text strings.Builder
	for _, c := range r.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	return text.String(), nil
}
