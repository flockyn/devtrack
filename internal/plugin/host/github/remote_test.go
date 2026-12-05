package github

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRepoPathFromRemote(t *testing.T) {
	base, _ := url.Parse("https://github.example.com")
	for remote, want := range map[string]string{
		"git@github.example.com:team/app.git":            "team/app",
		"ssh://git@github.example.com:2222/team/app.git": "team/app",
		"https://github.example.com/team/app.git":        "team/app",
		"https://github.example.com/team/app":            "team/app",
		"https://GitHub.Example.com/team/app.git":        "team/app",
		"http://github.example.com:8080/team/app.git":    "team/app",
		"https://github.example.com/team/app/":           "team/app",
	} {
		got, ok := repoPath(base, remote)
		assert.True(t, ok, remote)
		assert.Equal(t, want, got, remote)
	}
}

func TestRepoPathSkipsOtherRemotes(t *testing.T) {
	base, _ := url.Parse("https://github.example.com")
	for _, remote := range []string{
		"git@gitlab.example.com:team/app.git",
		"https://other.example.com/team/app.git",
		"https://github.example.com.evil.example/team/app.git",
		"https://github.example.com/team/sub/app.git",
		"https://github.example.com/team",
		"https://github.example.com/",
		"git@github.example.com:",
		"/srv/git/app.git",
		"",
	} {
		_, ok := repoPath(base, remote)
		assert.False(t, ok, remote)
	}
}

func TestHostOwnsOnlyRemotesOnItsGitHub(t *testing.T) {
	base, _ := url.Parse("https://github.example.com")
	h := &Host{base: base}

	assert.True(t, h.Owns("git@github.example.com:team/app.git"))
	assert.False(t, h.Owns("git@gitlab.example.com:team/app.git"))
	assert.False(t, h.Owns(""))
}
