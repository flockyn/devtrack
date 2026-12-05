package launchd

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/test/fixtures"
	mocks "github.com/flockyn/devtrack/test/mocks/scheduler"
)

var botBootout = launchctl("bootout", "gui/501/com.github.flockyn.devtrack.bot")

func newBot(t *testing.T) (Bot, *mocks.MockRunner) {
	t.Helper()
	run := mocks.NewMockRunner(t)
	dir := t.TempDir()
	return Bot{Dir: filepath.Join(dir, "LaunchAgents"), Logs: filepath.Join(dir, "state"), UID: 501, Run: run}, run
}

func TestBotPlistKeepsTheBotAlive(t *testing.T) {
	b := Bot{Logs: "/Users/you/.local/state/devtrack"}
	fixtures.AssertScheduler(t, "launchd/com.github.flockyn.devtrack.bot.golden.plist", b.Plist("/Users/you/My Apps/devtrack"))
}

func TestBotInstallWritesThePlistAndLoadsTheBot(t *testing.T) {
	b, run := newBot(t)
	path := filepath.Join(b.Dir, "com.github.flockyn.devtrack.bot.plist")
	expect(run, call{botBootout, errNotLoaded}, call{launchctl("bootstrap", "gui/501", path), nil})

	require.NoError(t, b.Install(context.Background(), "/usr/local/bin/devtrack"))

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(b.Plist("/usr/local/bin/devtrack")), string(got))
	assert.DirExists(t, b.Logs)
}

func TestBotRemoveUnloadsTheBotAndDeletesThePlist(t *testing.T) {
	b, run := newBot(t)
	path := filepath.Join(b.Dir, "com.github.flockyn.devtrack.bot.plist")
	expect(run, call{botBootout, errNotLoaded}, call{launchctl("bootstrap", "gui/501", path), nil}, call{botBootout, nil})
	require.NoError(t, b.Install(context.Background(), "/usr/local/bin/devtrack"))

	require.NoError(t, b.Remove(context.Background()))

	assert.NoFileExists(t, path)
}

func TestBotRemoveDoesNothingWhenNotInstalled(t *testing.T) {
	b, _ := newBot(t)
	assert.NoError(t, b.Remove(context.Background()))
}

func TestBotIsAService(t *testing.T) {
	var s scheduler.Service = Bot{}
	assert.Equal(t, "the launchd agent com.github.flockyn.devtrack.bot", s.Name())
}
