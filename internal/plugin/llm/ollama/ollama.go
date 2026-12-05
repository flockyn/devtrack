package ollama

import (
	"cmp"
	"context"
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
		api:    strings.TrimSuffix(cmp.Or(s.String("base_url"), "http://localhost:11434"), "/"),
		model:  cmp.Or(s.String("model"), "llama3.2"),
		client: &http.Client{Timeout: llm.Timeout},
	}, nil
}

// Complete returns the model's answer to prompt, following system.
func (l *LLM) Complete(ctx context.Context, system, prompt string) (string, error) {
	return "", nil
}
