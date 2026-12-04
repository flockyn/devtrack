package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
)

type greeter struct{ name string }

func TestBuildMakesTheSelectedPlugin(t *testing.T) {
	const kind config.Kind = "build"
	Register(kind, "hello", config.Spec{}, func(s config.Section) (any, error) {
		return greeter{name: s.String("who")}, nil
	})

	got, err := Build[greeter](kind, config.Section{"type": "hello", "who": "world"})
	require.NoError(t, err)
	assert.Equal(t, greeter{name: "world"}, got)
}
