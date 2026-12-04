package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

func TestSecretValue(t *testing.T) {
	lookup := lookupFrom(map[string]string{"TOKEN": "from-env", "EMPTY": ""})

	v, err := Secret("literal").Value(lookup)
	require.NoError(t, err)
	assert.Equal(t, "literal", v)

	v, err = Secret("env:TOKEN").Value(lookup)
	require.NoError(t, err)
	assert.Equal(t, "from-env", v)

	_, err = Secret("env:EMPTY").Value(lookup)
	assert.EqualError(t, err, "environment variable EMPTY is not set")

	_, err = Secret("env:MISSING").Value(lookup)
	assert.EqualError(t, err, "environment variable MISSING is not set")
}

func TestSecretEnvName(t *testing.T) {
	name, ok := Secret("env:TOKEN").EnvName()
	assert.True(t, ok)
	assert.Equal(t, "TOKEN", name)
	_, ok = Secret("token").EnvName()
	assert.False(t, ok)
}

func TestSecretMasked(t *testing.T) {
	assert.Equal(t, Secret(Mask), Secret("hunter2").Masked())
	assert.Equal(t, Secret("env:TOKEN"), Secret("env:TOKEN").Masked())
	assert.Equal(t, Secret(""), Secret("").Masked())
}

func TestSecretCheck(t *testing.T) {
	assert.NoError(t, Secret("plain").check())
	assert.NoError(t, Secret("env:_GOOD_1").check())
	assert.EqualError(t, Secret("env:1BAD").check(), `"1BAD" is not a valid environment variable name`)
	assert.EqualError(t, Secret("env:").check(), `"" is not a valid environment variable name`)
}

func TestRedactURL(t *testing.T) {
	tests := map[string]string{
		"https://you:pw@git.example.com/x.git":   "https://you:********@git.example.com/x.git",
		"https://token@git.example.com/x.git":    "https://********@git.example.com/x.git",
		"ssh://git@git.example.com/x.git":        "ssh://git@git.example.com/x.git",
		"git@git.example.com:you/x.git":          "git@git.example.com:you/x.git",
		"https://hooks.example.com/devtrack?a=1": "https://hooks.example.com/devtrack?a=1",
		"":                                       "",
	}
	for in, want := range tests {
		assert.Equal(t, want, redactURL(in), in)
	}
}

func TestSecretResolveReadsTheEnvironment(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_TOKEN", "from-env")

	v, err := Secret("env:DEVTRACK_TEST_TOKEN").Resolve()
	require.NoError(t, err)
	assert.Equal(t, "from-env", v)
}
