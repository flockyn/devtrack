package config

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultReturnsFreshSlices(t *testing.T) {
	a := Default()
	a.Schedule.Days[0] = "sun"
	a.Archive.Include[0] = "x"
	b := Default()
	assert.Equal(t, "mon", b.Schedule.Days[0])
	assert.Equal(t, "logs", b.Archive.Include[0])
}

func TestLocation(t *testing.T) {
	loc, err := (&Config{}).Location()
	require.NoError(t, err)
	assert.Equal(t, time.Local, loc)

	loc, err = (&Config{Timezone: "Asia/Tokyo"}).Location()
	require.NoError(t, err)
	assert.Equal(t, "Asia/Tokyo", loc.String())

	_, err = (&Config{Timezone: "Nowhere/Land"}).Location()
	assert.Error(t, err)
}

func TestGraceDuration(t *testing.T) {
	d, err := Archive{Grace: "7d"}.GraceDuration()
	require.NoError(t, err)
	assert.Equal(t, 7*24*time.Hour, d)

	d, err = Archive{Grace: "36h"}.GraceDuration()
	require.NoError(t, err)
	assert.Equal(t, 36*time.Hour, d)

	for _, bad := range []string{"", "soon", "-1d", "-2h", "d"} {
		_, err = Archive{Grace: bad}.GraceDuration()
		assert.Error(t, err, bad)
	}
}

// schemaKeys lists the dotted key of every field under t, skipping plugin
// sections.
func schemaKeys(t reflect.Type, prefix string) []string {
	var keys []string
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("toml"), ",")
		if !f.IsExported() || f.Type == reflect.TypeFor[Section]() || f.Type == reflect.TypeFor[[]Section]() {
			continue
		}
		key := join(prefix, name)
		keys = append(keys, key)
		if f.Type.Kind() == reflect.Struct {
			keys = append(keys, schemaKeys(f.Type, key)...)
		}
	}
	return keys
}

func TestExampleConfigCoversSchema(t *testing.T) {
	cfg, err := Parse("examples/config", readExample(t))
	require.NoError(t, err)
	present := map[string]bool{}
	for path := range cfg.pos {
		present[stripIndexes(path)] = true
	}
	for _, key := range schemaKeys(reflect.TypeFor[Config](), "") {
		assert.True(t, present[key], "examples/config lacks %s", key)
	}

	sections := map[Kind][]Section{KindHost: cfg.Hosts, KindLLM: {cfg.LLM}, KindOutput: cfg.Outputs}
	for kind, list := range sections {
		seen := map[string]bool{}
		for _, s := range list {
			name := s.String(kind.Selector())
			seen[name] = true
			spec, _ := Lookup(kind, name)
			for key := range spec.Keys {
				assert.Contains(t, s, key, "examples/config: %s %q lacks %s", kind, name, key)
			}
		}
		if kind == KindLLM {
			continue // only one [llm] fits; the others are listed in a comment
		}
		for _, name := range Names(kind) {
			assert.True(t, seen[name], "examples/config has no %s of type %q", kind, name)
		}
	}
}
