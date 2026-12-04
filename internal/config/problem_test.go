package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidationErrorFormatsEachProblem(t *testing.T) {
	err := &ValidationError{File: "/home/you/config", Problems: []Problem{
		{Key: "version", Line: 1, Message: "missing"},
		{Key: "llm", Message: "no line"},
		{Line: 3, Message: "no key"},
	}}
	assert.Equal(t, "/home/you/config:1: version: missing\n/home/you/config: llm: no line\n/home/you/config:3: no key", err.Error())
}

func TestProblemsAddPlacesKeyAndSortsByLine(t *testing.T) {
	ps := &problems{pos: positions{"a": 5, "b": 2}}
	ps.add("a", "first %d", 1)
	ps.add("b", "second")
	err := ps.err("config")
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, []Problem{{Key: "b", Line: 2, Message: "second"}, {Key: "a", Line: 5, Message: "first 1"}}, ve.Problems)
}

func TestProblemsErrIsNilWithoutProblems(t *testing.T) {
	assert.NoError(t, (&problems{}).err("config"))
}
