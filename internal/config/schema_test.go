package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// configKeys returns the key paths of the struct type t under prefix, by
// their toml tags, leaving out the tables in skip.
func configKeys(t reflect.Type, prefix string, skip map[string]bool) []string {
	var keys []string
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("toml"), ",")
		if name == "" {
			continue
		}
		path := join(prefix, name)
		switch {
		case skip[path]:
		case f.Type.Kind() == reflect.Struct:
			keys = append(keys, configKeys(f.Type, path, skip)...)
		default:
			keys = append(keys, path)
		}
	}
	return keys
}

// fieldsByPath returns the fields of every group by their path.
func fieldsByPath() map[string]Field {
	out := map[string]Field{}
	for _, g := range Groups() {
		for _, f := range g.Fields {
			out[f.Path] = f
		}
	}
	return out
}

func TestEveryConfigKeyHasAFieldWithADescription(t *testing.T) {
	skip := map[string]bool{"version": true, "hosts": true, "llm": true, "outputs": true, "diffs.override": true}
	fields := fieldsByPath()
	keys := configKeys(reflect.TypeFor[Config](), "", skip)
	for _, key := range keys {
		f, ok := fields[key]
		if assert.True(t, ok, "no field for %s", key) {
			assert.NotEmpty(t, f.About, key)
			assert.NotContains(t, f.About, "\n", key)
		}
	}
	assert.Len(t, fields, len(keys), "no field without a key")
}

func TestGroupsAreTheSectionsInOrder(t *testing.T) {
	var names []string
	for _, g := range Groups() {
		names = append(names, g.Name)
		assert.NotEmpty(t, g.About, g.Name)
	}
	assert.Equal(t, []string{"General", "Collect", "Schedule", "Log repo", "Report", "Pipeline", "Code hosts",
		"LLM", "Outputs", "Archive", "Diffs"}, names)
}

func TestFieldsTakeTheirDefaultsFromDefault(t *testing.T) {
	fields := fieldsByPath()
	assert.Equal(t, "17:00", fields["schedule.time"].Default)
	assert.Equal(t, true, fields["archive.enabled"].Default)
	assert.Equal(t, false, fields["collect.redaction.enabled"].Default)
	assert.Equal(t, int64(400), fields["diffs.max_lines"].Default)
	assert.Equal(t, []any{"mon", "tue", "wed", "thu", "fri"}, fields["schedule.days"].Default)
	assert.Equal(t, "the system's", fields["timezone"].DefaultText)
	assert.Equal(t, []string{"local", "remote"}, fields["pipeline.mode"].Choices)
	assert.Equal(t, TypeChoice, fields["pipeline.remote.drive_format"].Type)
	assert.Equal(t, []string{"docx", "pdf", "odt", "rtf", "html", "txt", "gdoc", "md"}, fields["pipeline.remote.drive_format"].Choices)
	assert.Equal(t, "docx", fields["pipeline.remote.drive_format"].Default)
	assert.True(t, fields["schedule.time"].Install)
	assert.True(t, fields["collect.roots"].Install)
	assert.False(t, fields["schedule.wait_deadline"].Install)
}

func TestEntryFieldsPutRequiredKeysFirstAndDescribeEach(t *testing.T) {
	var paths []string
	for _, f := range EntryFields(KindHost, "gitlab") {
		paths = append(paths, f.Path)
	}
	assert.Equal(t, []string{"url", "token", "mine", "requires_vpn", "ssl_verify"}, paths)

	fields := EntryFields(KindHost, "gitlab")
	assert.True(t, fields[0].Required)
	assert.Equal(t, TypeSecret, fields[1].Type)
	assert.False(t, fields[2].Required)
	assert.Equal(t, true, fields[4].Default)

	for _, kind := range []Kind{KindHost, KindLLM, KindOutput} {
		for _, name := range Names(kind) {
			for _, f := range EntryFields(kind, name) {
				assert.NotEmpty(t, f.About, "%s %s %s", kind, name, f.Path)
			}
		}
	}
	assert.Nil(t, EntryFields(KindHost, "nope"))
}

func TestDiffOverridesAreAListWithFixedFields(t *testing.T) {
	var diffs Group
	for _, g := range Groups() {
		if g.Name == "Diffs" {
			diffs = g
		}
	}
	require.NotNil(t, diffs.List)
	assert.Equal(t, "diffs.override", diffs.List.Table)
	assert.Equal(t, Kind(""), diffs.List.Kind)
	assert.Len(t, diffs.List.Fields, 3)
}

func TestMaskedHidesSecretsAndURLPasswords(t *testing.T) {
	assert.Equal(t, Mask, MaskValue(TypeSecret, "glpat-x"))
	assert.Equal(t, "env:TOKEN", MaskValue(TypeSecret, "env:TOKEN"))
	assert.Equal(t, "https://you:"+Mask+"@git.example.com/x", MaskValue(TypeString, "https://you:pw@git.example.com/x"))
	assert.Equal(t, "17:00", MaskValue(TypeString, "17:00"))
}
