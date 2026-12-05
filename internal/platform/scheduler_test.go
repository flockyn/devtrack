package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/internal/platform/scheduler/cron"
	"github.com/flockyn/devtrack/internal/platform/scheduler/launchd"
	"github.com/flockyn/devtrack/internal/platform/scheduler/schtasks"
	"github.com/flockyn/devtrack/internal/platform/scheduler/systemd"
	mocks "github.com/flockyn/devtrack/test/mocks/scheduler"
)

var (
	showEnvironment = scheduler.Command{Name: "systemctl", Args: []string{"--user", "show-environment"}}
	listCrontab     = scheduler.Command{Name: "crontab", Args: []string{"-l"}}
)

func TestSchedulerPrefersTheSystemdUserTimer(t *testing.T) {
	home := filepath.Join("home", "you")
	run := mocks.NewMockRunner(t)
	run.EXPECT().Run(mock.Anything, showEnvironment).Return("HOME=/home/you\n", nil).Once()

	s, err := NewScheduler(context.Background(), fakeEnv("linux", home, nil), run)
	require.NoError(t, err)
	assert.Equal(t, systemd.Timer{Dir: filepath.Join(home, ".config", "systemd", "user"), Run: run}, s)
}

func TestSchedulerUnitsFollowXDGConfigHome(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "cfg")
	run := mocks.NewMockRunner(t)
	run.EXPECT().Run(mock.Anything, showEnvironment).Return("", nil).Once()

	s, err := NewScheduler(context.Background(), fakeEnv("linux", "", map[string]string{"XDG_CONFIG_HOME": cfg}), run)
	require.NoError(t, err)
	assert.Equal(t, systemd.Timer{Dir: filepath.Join(cfg, "systemd", "user"), Run: run}, s)
}

func TestSchedulerFallsBackToCron(t *testing.T) {
	for name, listErr := range map[string]error{
		"with a crontab":    nil,
		"without a crontab": errors.New("crontab -l: exit status 1: no crontab for you"),
	} {
		t.Run(name, func(t *testing.T) {
			run := mocks.NewMockRunner(t)
			run.EXPECT().Run(mock.Anything, showEnvironment).Return("", errors.New("no user session")).Once()
			run.EXPECT().Run(mock.Anything, listCrontab).Return("", listErr).Once()

			s, err := NewScheduler(context.Background(), fakeEnv("linux", "/home/you", nil), run)
			require.NoError(t, err)
			assert.Equal(t, cron.Crontab{Run: run}, s)
		})
	}
}

func TestSchedulerUnsupportedWithoutSystemdOrCron(t *testing.T) {
	run := mocks.NewMockRunner(t)
	run.EXPECT().Run(mock.Anything, showEnvironment).Return("", errors.New("not found")).Once()
	run.EXPECT().Run(mock.Anything, listCrontab).Return("", errors.New("not found")).Once()

	_, err := NewScheduler(context.Background(), fakeEnv("linux", "/home/you", nil), run)
	assert.ErrorIs(t, err, scheduler.ErrUnsupported)
}

func TestSchedulerUsesALaunchAgentOnMacOS(t *testing.T) {
	home := filepath.Join("Users", "you")
	run := mocks.NewMockRunner(t)

	s, err := NewScheduler(context.Background(), fakeEnv("darwin", home, nil), run)
	require.NoError(t, err)
	assert.Equal(t, launchd.Agent{
		Dir:  filepath.Join(home, "Library", "LaunchAgents"),
		Logs: filepath.Join(home, ".local", "state", AppName),
		UID:  os.Getuid(),
		Run:  run,
	}, s)
}

func TestSchedulerLaunchAgentLogsFollowDevtrackHome(t *testing.T) {
	home, dt := filepath.Join("Users", "you"), filepath.Join(t.TempDir(), "dt")
	s, err := NewScheduler(context.Background(), fakeEnv("darwin", home, map[string]string{"DEVTRACK_HOME": dt}), mocks.NewMockRunner(t))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dt, "state"), s.(launchd.Agent).Logs)
}

func TestSchedulerLaunchAgentNeedsAHome(t *testing.T) {
	_, err := NewScheduler(context.Background(), fakeEnv("darwin", "", nil), mocks.NewMockRunner(t))
	assert.ErrorIs(t, err, ErrNoHome)
}

func TestSchedulerUsesAScheduledTaskOnWindows(t *testing.T) {
	home := filepath.Join("Users", "you")
	run := mocks.NewMockRunner(t)

	s, err := NewScheduler(context.Background(), fakeEnv("windows", home, nil), run)
	require.NoError(t, err)
	assert.Equal(t, schtasks.Task{Dir: filepath.Join(home, "AppData", "Local", AppName, "state"), Run: run}, s)
}

func TestSchedulerScheduledTaskNeedsAHome(t *testing.T) {
	_, err := NewScheduler(context.Background(), fakeEnv("windows", "", nil), mocks.NewMockRunner(t))
	assert.ErrorIs(t, err, ErrNoHome)
}

func TestServiceUsesASystemdUserService(t *testing.T) {
	home := filepath.Join("home", "you")
	run := mocks.NewMockRunner(t)
	run.EXPECT().Run(mock.Anything, showEnvironment).Return("", nil).Once()

	s, err := NewService(context.Background(), fakeEnv("linux", home, nil), run)
	require.NoError(t, err)
	assert.Equal(t, systemd.Service{Dir: filepath.Join(home, ".config", "systemd", "user"), Run: run}, s)
}

func TestServiceUnsupportedWithoutSystemd(t *testing.T) {
	run := mocks.NewMockRunner(t)
	run.EXPECT().Run(mock.Anything, showEnvironment).Return("", errors.New("no user session")).Once()

	_, err := NewService(context.Background(), fakeEnv("linux", "/home/you", nil), run)
	assert.ErrorIs(t, err, scheduler.ErrUnsupported)
}

func TestServiceUsesALaunchAgentOnMacOS(t *testing.T) {
	home := filepath.Join("Users", "you")
	run := mocks.NewMockRunner(t)

	s, err := NewService(context.Background(), fakeEnv("darwin", home, nil), run)
	require.NoError(t, err)
	assert.Equal(t, launchd.Bot{
		Dir:  filepath.Join(home, "Library", "LaunchAgents"),
		Logs: filepath.Join(home, ".local", "state", AppName),
		UID:  os.Getuid(),
		Run:  run,
	}, s)
}

func TestServiceUsesAScheduledTaskOnWindows(t *testing.T) {
	home := filepath.Join("Users", "you")
	run := mocks.NewMockRunner(t)

	s, err := NewService(context.Background(), fakeEnv("windows", home, map[string]string{"USERDOMAIN": "PC", "USERNAME": "you"}), run)
	require.NoError(t, err)
	assert.Equal(t, schtasks.Bot{Dir: filepath.Join(home, "AppData", "Local", AppName, "state"), User: `PC\you`, Run: run}, s)
}
