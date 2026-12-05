package plugin

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin/host"
	mocks "github.com/flockyn/devtrack/test/mocks/host"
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
	assert.ErrorIs(t, err, ErrUnknown)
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

func TestBuildMakesAHost(t *testing.T) {
	const kind config.Kind = "fakehosts"
	fake := mocks.NewMockHost(t)
	Register(kind, "fake", Def{New: func(config.Section) (any, error) { return fake, nil }})
	day := time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)
	want := []host.Change{{Number: 7, Title: "Add login", State: "merged", URL: "https://example.com/7", Pipeline: "success"}}
	branches := []host.Branch{{Remote: "https://example.com/team/app.git", Name: "login"}}
	fake.EXPECT().Changes(mock.Anything, day, branches).Return(want, nil)

	h, err := Build[host.Host](kind, config.Section{"type": "fake"})
	require.NoError(t, err)
	got, err := h.Changes(context.Background(), day, branches)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}
