package plugin

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
)

type greeter struct{ name string }

func TestBuildMakesTheSelectedPlugin(t *testing.T) {
	const kind config.Kind = "build"
	Register(kind, "hello", Def{New: func(s config.Section) (any, error) {
		return greeter{name: s.String("who")}, nil
	}})

	got, err := Build[greeter](kind, config.Section{"type": "hello", "who": "world"})
	require.NoError(t, err)
	assert.Equal(t, greeter{name: "world"}, got)
}

func TestRegisterSetsTheConfigSpec(t *testing.T) {
	const kind config.Kind = "spec"
	spec := config.Spec{Required: []string{"who"}}
	Register(kind, "hello", Def{Spec: spec, New: func(config.Section) (any, error) { return greeter{}, nil }})

	got, ok := config.Lookup(kind, "hello")
	require.True(t, ok, "config validation knows the plugin")
	assert.Equal(t, spec.Required, got.Required)
}

func TestBuildRejectsUnknownName(t *testing.T) {
	_, err := Build[greeter]("unknown", config.Section{"type": "nope"})
	assert.EqualError(t, err, `unknown type "nope"`)
}

func TestBuildRejectsWrongType(t *testing.T) {
	const kind config.Kind = "typed"
	Register(kind, "hello", Def{New: func(config.Section) (any, error) { return greeter{}, nil }})

	_, err := Build[fmt.Stringer](kind, config.Section{"type": "hello"})
	assert.EqualError(t, err, `type "hello" does not build a fmt.Stringer`)
}

func TestBuildReturnsFactoryError(t *testing.T) {
	const kind config.Kind = "failing"
	Register(kind, "broken", Def{New: func(config.Section) (any, error) { return nil, errors.New("no token") }})

	_, err := Build[greeter](kind, config.Section{"type": "broken"})
	assert.EqualError(t, err, "no token")
}
