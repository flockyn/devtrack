package systemd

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

func newService(t *testing.T) (Service, *mocks.MockRunner) {
	t.Helper()
	run := mocks.NewMockRunner(t)
	return Service{Dir: filepath.Join(t.TempDir(), "systemd", "user"), Run: run}, run
}

func TestServiceInstallWritesTheUnitAndStartsTheBot(t *testing.T) {
	s, run := newService(t)
	expect(run, systemctl("daemon-reload"), systemctl("enable", "devtrack-bot.service"), systemctl("restart", "devtrack-bot.service"))

	require.NoError(t, s.Install(context.Background(), "/home/you/My Apps/devtrack"))

	got, err := os.ReadFile(filepath.Join(s.Dir, "devtrack-bot.service"))
	require.NoError(t, err)
	fixtures.AssertScheduler(t, "systemd/devtrack-bot.golden.service", got)
}

func TestServiceRemoveStopsTheBotAndDeletesTheUnit(t *testing.T) {
	s, run := newService(t)
	expect(run, systemctl("daemon-reload"), systemctl("enable", "devtrack-bot.service"), systemctl("restart", "devtrack-bot.service"),
		systemctl("disable", "--now", "devtrack-bot.service"), systemctl("daemon-reload"))
	require.NoError(t, s.Install(context.Background(), "/usr/bin/devtrack"))

	require.NoError(t, s.Remove(context.Background()))

	assert.NoFileExists(t, filepath.Join(s.Dir, "devtrack-bot.service"))
}

func TestServiceRemoveDoesNothingWhenNotInstalled(t *testing.T) {
	s, _ := newService(t)
	assert.NoError(t, s.Remove(context.Background()))
}

func TestServiceIsAService(t *testing.T) {
	var s scheduler.Service = Service{}
	assert.Equal(t, "the systemd user service devtrack-bot.service", s.Name())
}
