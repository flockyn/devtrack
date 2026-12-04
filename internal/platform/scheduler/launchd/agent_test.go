package launchd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	mocks "github.com/flockyn/devtrack/test/mocks/scheduler"
)

var (
	bootout        = launchctl("bootout", "gui/501/com.github.flockyn.devtrack.daily")
	errNotLoaded   = errors.New("launchctl bootout gui/501/com.github.flockyn.devtrack.daily: exit status 3: Boot-out failed: 3: No such process")
	errNotInDomain = errors.New("launchctl bootout gui/501/com.github.flockyn.devtrack.daily: exit status 113: Could not find specified service")
)

func launchctl(args ...string) scheduler.Command {
	return scheduler.Command{Name: "launchctl", Args: args}
}

func newAgent(t *testing.T) (Agent, *mocks.MockRunner) {
	t.Helper()
	run := mocks.NewMockRunner(t)
	dir := t.TempDir()
	return Agent{
		Dir:   filepath.Join(dir, "Library", "LaunchAgents"),
		Logs:  filepath.Join(dir, "state"),
		UID:   501,
		Local: time.UTC,
		Run:   run,
	}, run
}

func bootstrap(a Agent) scheduler.Command {
	return launchctl("bootstrap", "gui/501", a.path())
}

// call is a launchctl call and the error it fails with.
type call struct {
	c   scheduler.Command
	err error
}

// expect makes run answer the launchctl calls in order.
func expect(run *mocks.MockRunner, calls ...call) {
	ordered := make([]*mock.Call, len(calls))
	for i, c := range calls {
		ordered[i] = run.EXPECT().Run(mock.Anything, c.c).Return("", c.err).Once()
	}
	mock.InOrder(ordered...)
}

// assertPlist checks that the agent's plist on disk is the one for s.
func assertPlist(t *testing.T, a Agent, s scheduler.Schedule) {
	t.Helper()
	want, err := a.Plist(s)
	require.NoError(t, err)
	got, err := os.ReadFile(a.path())
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

func TestInstallWritesThePlistAndLoadsTheAgent(t *testing.T) {
	for name, err := range map[string]error{"not loaded": errNotLoaded, "unknown service": errNotInDomain} {
		t.Run(name, func(t *testing.T) {
			a, run := newAgent(t)
			expect(run, call{bootout, err}, call{bootstrap(a), nil})

			require.NoError(t, a.Install(context.Background(), weekdays()))

			assert.FileExists(t, filepath.Join(a.Dir, "com.github.flockyn.devtrack.daily.plist"))
			assertPlist(t, a, weekdays())
			assert.DirExists(t, a.Logs)
		})
	}
}

func TestInstallReplacesALoadedAgent(t *testing.T) {
	a, run := newAgent(t)
	expect(run, call{bootout, errNotLoaded}, call{bootstrap(a), nil}, call{bootout, nil}, call{bootstrap(a), nil})
	require.NoError(t, a.Install(context.Background(), weekdays()))

	later := weekdays()
	later.Time = "18:30"
	require.NoError(t, a.Install(context.Background(), later))
	assertPlist(t, a, later)
}

func TestInstallStopsWhenLaunchctlFails(t *testing.T) {
	t.Run("bootout", func(t *testing.T) {
		a, run := newAgent(t)
		expect(run, call{bootout, assert.AnError})
		assert.ErrorIs(t, a.Install(context.Background(), weekdays()), assert.AnError)
	})
	t.Run("bootstrap", func(t *testing.T) {
		a, run := newAgent(t)
		expect(run, call{bootout, nil}, call{bootstrap(a), assert.AnError})
		assert.ErrorIs(t, a.Install(context.Background(), weekdays()), assert.AnError)
	})
}

func TestInstalledReportsThePlist(t *testing.T) {
	a, run := newAgent(t)
	installed, err := a.Installed(context.Background())
	require.NoError(t, err)
	assert.False(t, installed)

	expect(run, call{bootout, errNotLoaded}, call{bootstrap(a), nil})
	require.NoError(t, a.Install(context.Background(), weekdays()))
	installed, err = a.Installed(context.Background())
	require.NoError(t, err)
	assert.True(t, installed)
}

func TestRemoveUnloadsTheAgentAndDeletesThePlist(t *testing.T) {
	for name, err := range map[string]error{"loaded": nil, "not loaded": errNotLoaded} {
		t.Run(name, func(t *testing.T) {
			a, run := newAgent(t)
			expect(run, call{bootout, errNotLoaded}, call{bootstrap(a), nil}, call{bootout, err})
			require.NoError(t, a.Install(context.Background(), weekdays()))

			require.NoError(t, a.Remove(context.Background()))
			assert.NoFileExists(t, a.path())
		})
	}
}

func TestRemoveKeepsThePlistWhenBootoutFails(t *testing.T) {
	a, run := newAgent(t)
	expect(run, call{bootout, errNotLoaded}, call{bootstrap(a), nil}, call{bootout, assert.AnError})
	require.NoError(t, a.Install(context.Background(), weekdays()))

	assert.ErrorIs(t, a.Remove(context.Background()), assert.AnError)
	assert.FileExists(t, a.path())
}

func TestRemoveDoesNothingWhenNotInstalled(t *testing.T) {
	a, _ := newAgent(t)
	assert.NoError(t, a.Remove(context.Background()))
}

func TestAgentIsAScheduler(t *testing.T) {
	var s scheduler.Scheduler = Agent{}
	assert.Equal(t, "the launchd agent com.github.flockyn.devtrack.daily", s.Name())
}
