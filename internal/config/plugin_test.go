package config

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

const testKind Kind = "test"

func TestKindSelector(t *testing.T) {
	assert.Equal(t, "type", KindHost.Selector())
	assert.Equal(t, "type", KindOutput.Selector())
	assert.Equal(t, "provider", KindLLM.Selector())
}

func TestRegisterLookupAndNames(t *testing.T) {
	Register(testKind, "zeta", Spec{})
	Register(testKind, "alpha", Spec{Required: []string{"a"}})
	Register(testKind, "alpha", Spec{Required: []string{"b"}})

	spec, ok := Lookup(testKind, "alpha")
	assert.True(t, ok)
	assert.Equal(t, []string{"b"}, spec.Required, "a later Register replaces the spec")
	_, ok = Lookup(testKind, "missing")
	assert.False(t, ok)
	assert.Equal(t, []string{"alpha", "zeta"}, Names(testKind))
	assert.Empty(t, Names("nothing"))
}

func TestSectionGetters(t *testing.T) {
	s := Section{"s": "text", "n": int64(3), "b": true, "l": []any{"x", 1, "y"}, "k": "env:K"}
	assert.Equal(t, "text", s.String("s"))
	assert.Equal(t, "", s.String("n"))
	assert.Equal(t, int64(3), s.Int("n"))
	assert.Equal(t, int64(0), s.Int("s"))
	assert.True(t, s.Bool("b"))
	assert.False(t, s.Bool("missing"))
	assert.True(t, s.BoolOr("missing", true))
	assert.True(t, s.BoolOr("b", false))
	assert.False(t, s.BoolOr("s", false))
	assert.Equal(t, []string{"x", "y"}, s.Strings("l"))
	assert.Empty(t, s.Strings("missing"))
	assert.Equal(t, Secret("env:K"), s.Secret("k"))
}

func TestKeyError(t *testing.T) {
	inner := errors.New("bad")
	err := &KeyError{Key: "format", Err: inner}
	assert.EqualError(t, err, "format: bad")
	assert.ErrorIs(t, err, inner)
}

func checkTestSection(kind Kind, s Section) []Problem {
	ps := &problems{pos: positions{"p": 1, "p.type": 2}}
	sectionCheck{ps: ps, kind: kind, path: "p"}.run(s)
	return ps.list
}

func TestSectionCheck(t *testing.T) {
	const kind Kind = "check"
	Register(kind, "typed", Spec{
		Keys: map[string]ValueType{
			"s": TypeString, "sec": TypeSecret, "u": TypeURL, "i": TypeInt, "b": TypeBool, "l": TypeStrings,
		},
		Required: []string{"s"},
	})
	tests := map[string]struct {
		in   Section
		want []Problem
	}{
		"valid": {
			in: Section{"type": "typed", "s": "x", "sec": "env:A", "u": "https://example.com", "i": int64(1),
				"b": true, "l": []any{"a"}},
		},
		"empty url is allowed": {in: Section{"type": "typed", "s": "x", "u": ""}},
		"missing selector": {
			in:   Section{"s": "x"},
			want: []Problem{{Key: "p", Line: 1, Message: "missing type; one of: typed"}},
		},
		"unknown plugin": {
			in:   Section{"type": "nope"},
			want: []Problem{{Key: "p.type", Line: 2, Message: `unknown type "nope"; one of: typed`}},
		},
		"wrong types": {
			in: Section{"type": "typed", "s": int64(1), "sec": "env:1", "u": "ftp://x", "i": "1", "b": "yes",
				"l": []any{int64(1)}, "extra": 1},
			want: []Problem{
				{Key: "p.b", Line: 1, Message: `want true or false, got "yes"`},
				{Key: "p.extra", Line: 1, Message: "unknown key"},
				{Key: "p.i", Line: 1, Message: `want an integer, got "1"`},
				{Key: "p.l", Line: 1, Message: "want an array of strings, got 1"},
				{Key: "p.s", Line: 1, Message: "want a string, got 1"},
				{Key: "p.sec", Line: 1, Message: `"1" is not a valid environment variable name`},
				{Key: "p.u", Line: 1, Message: `"ftp://x" is not an http or https URL`},
			},
		},
		"not a list": {
			in:   Section{"type": "typed", "s": "x", "l": "a"},
			want: []Problem{{Key: "p.l", Line: 1, Message: `want an array of strings, got "a"`}},
		},
		"missing required": {
			in:   Section{"type": "typed", "s": ""},
			want: []Problem{{Key: "p.s", Line: 1, Message: "missing; this key is required"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, checkTestSection(kind, tt.in))
		})
	}
}

func TestSectionCheckRunsValidate(t *testing.T) {
	const kind Kind = "hook"
	calls := 0
	Register(kind, "hooked", Spec{
		Keys: map[string]ValueType{"mode": TypeString},
		Validate: func(s Section) error {
			calls++
			switch s.String("mode") {
			case "key":
				return &KeyError{Key: "mode", Err: errors.New("bad mode")}
			case "section":
				return errors.New("bad section")
			}
			return nil
		},
	})
	assert.Empty(t, checkTestSection(kind, Section{"type": "hooked", "mode": "ok"}))
	assert.Equal(t, []Problem{{Key: "p.mode", Line: 1, Message: "bad mode"}},
		checkTestSection(kind, Section{"type": "hooked", "mode": "key"}))
	assert.Equal(t, []Problem{{Key: "p", Line: 1, Message: "bad section"}},
		checkTestSection(kind, Section{"type": "hooked", "mode": "section"}))
	assert.Equal(t, 3, calls)

	checkTestSection(kind, Section{"type": "hooked", "mode": int64(1)})
	assert.Equal(t, 3, calls, "Validate is skipped when the keys are already wrong")
}
