package platform

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInsecureFileErrorMessage(t *testing.T) {
	err := &InsecureFileError{
		Path:    "/home/u/.config/devtrack/config",
		Problem: "is accessible by group or others (mode 0644, want 0600)",
		Fix:     "chmod 600 /home/u/.config/devtrack/config",
	}
	assert.Equal(t,
		"/home/u/.config/devtrack/config is accessible by group or others (mode 0644, want 0600); "+
			"fix it with: chmod 600 /home/u/.config/devtrack/config",
		err.Error())
}

func TestInsecureFileErrorUnwrapsWithErrorsAs(t *testing.T) {
	wrapped := fmt.Errorf("load config: %w", &InsecureFileError{Path: "p", Problem: "is open", Fix: "fix p"})

	var insecure *InsecureFileError
	require.True(t, errors.As(wrapped, &insecure))
	assert.Equal(t, "fix p", insecure.Fix)
	assert.Equal(t, "load config: p is open; fix it with: fix p", wrapped.Error())
}
