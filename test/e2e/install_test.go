package e2e_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/flockyn/devtrack/test/fixtures"
)

// scheduled returns the command that registers the daily run on this system.
func scheduled() string {
	switch runtime.GOOS {
	case "darwin":
		return "launchctl bootstrap"
	case "windows":
		return "schtasks /Create /XML"
	}
	return "systemctl --user enable --now devtrack-daily.timer"
}

func TestInstallAddsTheHooksAndSchedulesTheDailyRun(t *testing.T) {
	u := newUser(t)
	u.configure("[schedule]\ndays = ['mon']\ntime = '18:00'\n")

	out := u.run(u.root, "install")

	assert.Contains(t, out, "Added to "+u.global+":\n")
	assert.Contains(t, fixtures.ReadFile(t, u.global), "[includeIf \"gitdir:")
	assert.Contains(t, fixtures.ReadFile(t, filepath.Join(u.home, "state", "git", "hooks", "post-commit")),
		"devtrack='"+filepath.ToSlash(u.bin)+"'\n")
	assert.Contains(t, out, "Scheduled devtrack daily with ")
	assert.Contains(t, u.stubbed(), scheduled())
}
