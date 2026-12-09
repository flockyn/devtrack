package openai

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/llm"
)

// init registers the plugin under the built-in openai spec, so config
// validation stays the same.
func init() {
	spec, ok := config.Lookup(config.KindLLM, "openai")
	if !ok {
		panic("openai: no built-in config spec")
	}
	plugin.Register(config.KindLLM, "openai", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// The model and API URL when the [llm] section gives none.
const (
	DefaultModel   = "gpt-4o-mini"
	DefaultBaseURL = "https://api.openai.com/v1"
)

// LLM completes prompts through an OpenAI-compatible Chat Completions API.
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
		return nil, fmt.Errorf("openai api_key: %w", err)
	}
	return &LLM{
		api:    strings.TrimSuffix(cmp.Or(s.String("base_url"), DefaultBaseURL), "/"),
		model:  cmp.Or(s.String("model"), DefaultModel),
		key:    key,
		client: &http.Client{Timeout: llm.Timeout},
	}, nil
}

// message is one turn of a chat conversation.
type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// request is the body of a Chat Completions call.
type request struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	Messages  []message `json:"messages"`
}

// reply holds the fields read from a Chat Completions response or error.
type reply struct {
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
}

// Complete returns the model's answer to prompt, following system: the
// content of the first choice.
func (l *LLM) Complete(ctx context.Context, system, prompt string) (string, error) {
	body, err := json.Marshal(request{
		Model: l.model, MaxTokens: llm.MaxTokens,
		Messages: []message{{Role: "system", Content: system}, {Role: "user", Content: prompt}},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.api+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	if l.key != "" {
		req.Header.Set("Authorization", "Bearer "+l.key)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := l.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("openai: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var r reply
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", fmt.Errorf("openai: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("openai: %s: %s", resp.Status, r.Error.Message)
	}
	if len(r.Choices) == 0 {
		return "", errors.New("openai: the reply has no choices")
	}
	return r.Choices[0].Message.Content, nil
}
