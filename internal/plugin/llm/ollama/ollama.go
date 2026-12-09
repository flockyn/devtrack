package ollama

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

// init registers the plugin under the built-in ollama spec, so config
// validation stays the same.
func init() {
	spec, ok := config.Lookup(config.KindLLM, "ollama")
	if !ok {
		panic("ollama: no built-in config spec")
	}
	plugin.Register(config.KindLLM, "ollama", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// The model and server URL when the [llm] section gives none.
const (
	DefaultModel   = "llama3.2"
	DefaultBaseURL = "http://localhost:11434"
)

// LLM completes prompts with a model served by Ollama.
type LLM struct {
	api    string // base URL of the Ollama server
	model  string
	client *http.Client
}

// New makes an LLM from a valid [llm] section, with the default model and
// server URL when it gives none.
func New(s config.Section) (*LLM, error) {
	return &LLM{
		api:    strings.TrimSuffix(cmp.Or(s.String("base_url"), DefaultBaseURL), "/"),
		model:  cmp.Or(s.String("model"), DefaultModel),
		client: &http.Client{Timeout: llm.Timeout},
	}, nil
}

// message is one turn of a chat conversation.
type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// options are the model parameters of a chat call.
type options struct {
	NumPredict int `json:"num_predict"`
}

// request is the body of a chat call.
type request struct {
	Model    string    `json:"model"`
	Stream   bool      `json:"stream"`
	Messages []message `json:"messages"`
	Options  options   `json:"options"`
}

// reply holds the fields read from a chat response or error.
type reply struct {
	Error   string  `json:"error"`
	Message message `json:"message"`
}

// Complete returns the model's answer to prompt, following system.
func (l *LLM) Complete(ctx context.Context, system, prompt string) (string, error) {
	body, err := json.Marshal(request{
		Model:    l.model,
		Messages: []message{{Role: "system", Content: system}, {Role: "user", Content: prompt}},
		Options:  options{NumPredict: llm.MaxTokens},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.api+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := l.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("ollama: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var r reply
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", fmt.Errorf("ollama: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ollama: %s: %s", resp.Status, r.Error)
	}
	return r.Message.Content, nil
}
