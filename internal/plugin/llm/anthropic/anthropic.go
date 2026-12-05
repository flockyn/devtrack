package anthropic

import (
	"cmp"
	"context"
	"errors"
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
		api:    strings.TrimSuffix(cmp.Or(s.String("base_url"), "https://api.anthropic.com"), "/"),
		model:  cmp.Or(s.String("model"), "claude-sonnet-5-5"),
		key:    key,
		client: &http.Client{Timeout: llm.Timeout},
	}, nil
}

// Complete returns the model's answer to prompt, following system.
func (l *LLM) Complete(_ context.Context, _, _ string) (string, error) {
	return "", errors.New("not implemented")
}
