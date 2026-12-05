package llm

import (
	"context"
	"time"
)

// Limits every plugin applies to one Complete call.
const (
	Timeout   = 2 * time.Minute
	MaxTokens = 4096
)

// LLM completes prompts with a language model.
type LLM interface {
	// Complete returns the model's answer to prompt, following system.
	Complete(ctx context.Context, system, prompt string) (string, error)
}
