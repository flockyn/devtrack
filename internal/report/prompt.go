package report

import (
	"fmt"
	"os"
)

// DefaultPrompt is the report.prompt value that selects the built-in prompt.
const DefaultPrompt = "default"

// LoadPrompt returns the built-in prompt for "" or DefaultPrompt, else the
// prompt file at path.
func LoadPrompt(path string) (string, error) {
	if path == "" || path == DefaultPrompt {
		b, err := embedded.ReadFile("templates/prompt.md")
		return string(b), err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("report: read prompt: %w", err)
	}
	return string(b), nil
}
