package platform

import (
	"context"
	"os"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/internal/platform/scheduler/cron"
	"github.com/flockyn/devtrack/internal/platform/scheduler/launchd"
	"github.com/flockyn/devtrack/internal/platform/scheduler/systemd"
)

// NewScheduler returns the scheduler backend for env's system: a LaunchAgent
// on macOS, else the systemd user timer when a user session answers, else the
// crontab. It returns scheduler.ErrUnsupported when none works, and on Windows.
func NewScheduler(ctx context.Context, env Env, run scheduler.Runner) (scheduler.Scheduler, error) {
	switch env.GOOS {
	case "darwin":
		return launchAgent(env, run)
	case "windows":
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
	base, err := xdgBase(env, "XDG_CONFIG_HOME", ".config")
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "systemd", "user"), nil
}

// launchAgent returns the user's LaunchAgent, logging to the state directory.
func launchAgent(env Env, run scheduler.Runner) (scheduler.Scheduler, error) {
	if env.Home == "" {
		return nil, ErrNoHome
	}
	paths, err := ResolvePaths(env)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(env.Home, "Library", "LaunchAgents")
	return launchd.Agent{Dir: dir, Logs: paths.State, UID: os.Getuid(), Run: run}, nil
}
