package platform

import (
	"context"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/internal/platform/scheduler/cron"
	"github.com/flockyn/devtrack/internal/platform/scheduler/systemd"
)

// NewScheduler returns the scheduler backend for env's system: the systemd
// user timer when a user session answers, else the crontab. It returns
// scheduler.ErrUnsupported when neither works, and on macOS and Windows.
func NewScheduler(ctx context.Context, env Env, run scheduler.Runner) (scheduler.Scheduler, error) {
	if env.GOOS == "darwin" || env.GOOS == "windows" {
		return nil, scheduler.ErrUnsupported
	}
	systemctl := scheduler.Command{Name: "systemctl", Args: []string{"--user", "show-environment"}}
	if _, err := run.Run(ctx, systemctl); err == nil {
		dir, err := userUnitDir(env)
		if err != nil {
			return nil, err
		}
		return systemd.Timer{Dir: dir, Run: run}, nil
	}
	crontab := cron.Crontab{Run: run}
	if crontab.Available(ctx) {
		return crontab, nil
	}
	return nil, scheduler.ErrUnsupported
}

// userUnitDir returns systemd's user unit directory under the XDG config home.
func userUnitDir(env Env) (string, error) {
	if v := env.get("XDG_CONFIG_HOME"); filepath.IsAbs(v) {
		return filepath.Join(v, "systemd", "user"), nil
	}
	if env.Home == "" {
		return "", ErrNoHome
	}
	return filepath.Join(env.Home, ".config", "systemd", "user"), nil
}
