package systemd

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	mocks "github.com/flockyn/devtrack/test/mocks/scheduler"
)

func systemctl(args ...string) scheduler.Command {
	return scheduler.Command{Name: "systemctl", Args: append([]string{"--user"}, args...)}
}

// expect makes run accept the systemctl calls in order.
func expect(run *mocks.MockRunner, calls ...scheduler.Command) {
	ordered := make([]*mock.Call, len(calls))
	for i, c := range calls {
		ordered[i] = run.EXPECT().Run(mock.Anything, c).Return("", nil).Once()
	}
	mock.InOrder(ordered...)
}

func newTimer(t *testing.T) (Timer, *mocks.MockRunner) {
	t.Helper()
	run := mocks.NewMockRunner(t)
	return Timer{Dir: filepath.Join(t.TempDir(), "systemd", "user"), Run: run}, run
}

func TestInstallWritesUnitsAndEnablesTheTimer(t *testing.T) {
	timer, run := newTimer(t)
	expect(run, systemctl("daemon-reload"), systemctl("enable", "--now", "devtrack-daily.timer"))

	require.NoError(t, timer.Install(context.Background(), weekdays(t)))

	wantService, wantTimer, err := Units(weekdays(t))
	require.NoError(t, err)
	gotService, err := os.ReadFile(filepath.Join(timer.Dir, "devtrack-daily.service"))
	require.NoError(t, err)
	gotTimer, err := os.ReadFile(filepath.Join(timer.Dir, "devtrack-daily.timer"))
	require.NoError(t, err)
	assert.Equal(t, string(wantService), string(gotService))
	assert.Equal(t, string(wantTimer), string(gotTimer))
}

func TestInstallStopsWhenSystemctlFails(t *testing.T) {
	timer, run := newTimer(t)
	run.EXPECT().Run(mock.Anything, systemctl("daemon-reload")).Return("", assert.AnError).Once()
	assert.ErrorIs(t, timer.Install(context.Background(), weekdays(t)), assert.AnError)
}

func TestRemoveDisablesTheTimerAndDeletesTheUnits(t *testing.T) {
	timer, run := newTimer(t)
	expect(run, systemctl("daemon-reload"), systemctl("enable", "--now", "devtrack-daily.timer"),
		systemctl("disable", "--now", "devtrack-daily.timer"), systemctl("daemon-reload"))
	require.NoError(t, timer.Install(context.Background(), weekdays(t)))

	require.NoError(t, timer.Remove(context.Background()))
	assert.NoFileExists(t, filepath.Join(timer.Dir, "devtrack-daily.service"))
	assert.NoFileExists(t, filepath.Join(timer.Dir, "devtrack-daily.timer"))
}

func TestRemoveDoesNothingWhenNotInstalled(t *testing.T) {
	timer, _ := newTimer(t)
	assert.NoError(t, timer.Remove(context.Background()))
}

func TestInstalledReportsTheTimerUnit(t *testing.T) {
	timer, run := newTimer(t)
	installed, err := timer.Installed(context.Background())
	require.NoError(t, err)
	assert.False(t, installed)

	expect(run, systemctl("daemon-reload"), systemctl("enable", "--now", "devtrack-daily.timer"))
	require.NoError(t, timer.Install(context.Background(), weekdays(t)))
	installed, err = timer.Installed(context.Background())
	require.NoError(t, err)
	assert.True(t, installed)
}

func TestTimerIsAScheduler(t *testing.T) {
	var s scheduler.Scheduler = Timer{}
	assert.Equal(t, "the systemd user timer devtrack-daily.timer", s.Name())
}
