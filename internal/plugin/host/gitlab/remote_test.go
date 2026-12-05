package gitlab

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProjectPathFromRemote(t *testing.T) {
	base, _ := url.Parse("https://gitlab.example.com")
	for remote, want := range map[string]string{
		"git@gitlab.example.com:team/app.git":                 "team/app",
		"git@gitlab.example.com:group/sub/deep/app.git":       "group/sub/deep/app",
		"ssh://git@gitlab.example.com:2222/group/sub/app.git": "group/sub/app",
		"https://gitlab.example.com/group/sub/app.git":        "group/sub/app",
		"https://gitlab.example.com/team/app":                 "team/app",
		"https://GitLab.Example.com/team/app.git":             "team/app",
		"http://gitlab.example.com:8080/team/app.git":         "team/app",
		"https://gitlab.example.com/team/app/":                "team/app",
	} {
		got, ok := projectPath(base, remote)
		assert.True(t, ok, remote)
		assert.Equal(t, want, got, remote)
	}
}

func TestProjectPathUnderABasePath(t *testing.T) {
	base, _ := url.Parse("https://example.com/gitlab/")

	got, ok := projectPath(base, "https://example.com/gitlab/team/app.git")
	assert.True(t, ok)
	assert.Equal(t, "team/app", got)

	got, ok = projectPath(base, "git@example.com:team/app.git")
	assert.True(t, ok)
	assert.Equal(t, "team/app", got)
}

func TestProjectPathSkipsOtherRemotes(t *testing.T) {
	base, _ := url.Parse("https://gitlab.example.com")
	for _, remote := range []string{
		"git@github.example.com:team/app.git",
		"https://other.example.com/team/app.git",
		"https://gitlab.example.com.evil.example/team/app.git",
		"https://gitlab.example.com/",
		"git@gitlab.example.com:",
		"/srv/git/app.git",
		"",
	} {
		_, ok := projectPath(base, remote)
		assert.False(t, ok, remote)
	}
}

func TestHostOwnsOnlyRemotesOnItsGitLab(t *testing.T) {
	base, _ := url.Parse("https://gitlab.example.com")
	h := &Host{base: base}

	assert.True(t, h.Owns("git@gitlab.example.com:team/app.git"))
	assert.False(t, h.Owns("git@github.example.com:team/app.git"))
	assert.False(t, h.Owns(""))
}
