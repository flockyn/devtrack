package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuiltinPluginsAreRegistered(t *testing.T) {
	assert.Equal(t, []string{"github", "gitlab"}, Names(KindHost))
	assert.Equal(t, []string{"anthropic", "ollama", "openai"}, Names(KindLLM))
	assert.Equal(t, []string{"file", "gdrive", "telegram", "webhook"}, Names(KindOutput))
}

func TestBuiltinSecretsAreTyped(t *testing.T) {
	secrets := map[Kind]map[string]string{
		KindHost:   {"gitlab": "token", "github": "token"},
		KindLLM:    {"anthropic": "api_key", "openai": "api_key", "ollama": "api_key"},
		KindOutput: {"telegram": "token", "gdrive": "client_secret", "webhook": "secret"},
	}
	for kind, byName := range secrets {
		for name, key := range byName {
			spec, ok := Lookup(kind, name)
			if assert.True(t, ok, name) {
				assert.Equal(t, TypeSecret, spec.Keys[key], "%s %s", name, key)
			}
		}
	}
}

func TestValidateGDrive(t *testing.T) {
	for _, ok := range []string{"", "docx", "md"} {
		assert.NoError(t, validateGDrive(Section{"format": ok}), ok)
	}
	err := validateGDrive(Section{"format": "pdf"})
	var ke *KeyError
	if assert.ErrorAs(t, err, &ke) {
		assert.Equal(t, "format", ke.Key)
	}
}

func TestBuiltinHostsTakeMineAsABool(t *testing.T) {
	for _, s := range []Section{
		{"type": "gitlab", "url": "https://gitlab.example.com", "token": "env:T"},
		{"type": "github", "token": "env:T"},
	} {
		s["mine"] = true
		assert.Empty(t, checkTestSection(KindHost, s), s["type"])
		s["mine"] = "yes"
		assert.Equal(t, []Problem{{Key: "p.mine", Line: 1, Message: `want true or false, got "yes"`}},
			checkTestSection(KindHost, s), s["type"])
	}
}

func TestBuiltinHostsTakeSSLVerifyAsABool(t *testing.T) {
	for _, s := range []Section{
		{"type": "gitlab", "url": "https://gitlab.example.com", "token": "env:T"},
		{"type": "github", "token": "env:T"},
	} {
		s["ssl_verify"] = false
		assert.Empty(t, checkTestSection(KindHost, s), s["type"])
		s["ssl_verify"] = "no"
		assert.Equal(t, []Problem{{Key: "p.ssl_verify", Line: 1, Message: `want true or false, got "no"`}},
			checkTestSection(KindHost, s), s["type"])
	}
}
