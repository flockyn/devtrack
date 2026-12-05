package report

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadPromptDefault(t *testing.T) {
	for _, name := range []string{"", DefaultPrompt} {
		p, err := LoadPrompt(name)
		require.NoError(t, err)
		for _, rule := range []string{"hand-written line", "Statuses come only from the data", "deployed", "SHA", "Meetings"} {
			assert.Contains(t, p, rule)
		}
	}
}

func TestLoadPromptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prompt.md")
	require.NoError(t, os.WriteFile(path, []byte("Merge it.\n"), 0o600))

	p, err := LoadPrompt(path)
	require.NoError(t, err)
	assert.Equal(t, "Merge it.\n", p)

	_, err = LoadPrompt(filepath.Join(t.TempDir(), "missing.md"))
	assert.ErrorContains(t, err, "report: read prompt")
}
