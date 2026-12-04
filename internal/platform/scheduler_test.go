package platform

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/internal/platform/scheduler/cron"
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

func TestSchedulerUnsupportedOnMacOSAndWindows(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			_, err := NewScheduler(context.Background(), fakeEnv(goos, "/home/you", nil), mocks.NewMockRunner(t))
			assert.ErrorIs(t, err, scheduler.ErrUnsupported)
		})
	}
}
