package platform

import (
	"context"
	"os"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/internal/platform/scheduler/cron"
	"github.com/flockyn/devtrack/internal/platform/scheduler/launchd"
	"github.com/flockyn/devtrack/internal/platform/scheduler/schtasks"
	"github.com/flockyn/devtrack/internal/platform/scheduler/systemd"
)

// NewScheduler returns the scheduler backend for env's system: a LaunchAgent
// on macOS, a scheduled task on Windows, else the systemd user timer when a
// user session answers, else the crontab, else scheduler.ErrUnsupported.
func NewScheduler(ctx context.Context, env Env, run scheduler.Runner) (scheduler.Scheduler, error) {
	switch env.GOOS {
	case "darwin":
		a, err := launchAgent(env, run)
		if err != nil {
			return nil, err
		}
		return a, nil
	case "windows":
		paths, err := ResolvePaths(env)
		if err != nil {
			return nil, err
		}
		return schtasks.Task{Dir: paths.State, Run: run}, nil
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
func launchAgent(env Env, run scheduler.Runner) (launchd.Agent, error) {
	if env.Home == "" {
		return launchd.Agent{}, ErrNoHome
	}
	paths, err := ResolvePaths(env)
	if err != nil {
		return launchd.Agent{}, err
	}
	dir := filepath.Join(env.Home, "Library", "LaunchAgents")
	return launchd.Agent{Dir: dir, Logs: paths.State, UID: os.Getuid(), Run: run}, nil
}

// NewService returns the service backend that keeps the bot running on env's
// system: a LaunchAgent on macOS, a scheduled task on Windows, else a systemd
// user service when a user session answers, else scheduler.ErrUnsupported.
func NewService(ctx context.Context, env Env, run scheduler.Runner) (scheduler.Service, error) {
	switch env.GOOS {
	case "darwin":
		a, err := launchAgent(env, run)
		if err != nil {
			return nil, err
		}
		return launchd.Bot{Dir: a.Dir, Logs: a.Logs, UID: a.UID, Run: run}, nil
	case "windows":
		paths, err := ResolvePaths(env)
		if err != nil {
			return nil, err
		}
		return schtasks.Bot{Dir: paths.State, User: env.get("USERDOMAIN") + `\` + env.get("USERNAME"), Run: run}, nil
	}
	systemctl := scheduler.Command{Name: "systemctl", Args: []string{"--user", "show-environment"}}
	if _, err := run.Run(ctx, systemctl); err != nil {
		return nil, scheduler.ErrUnsupported
	}
	dir, err := userUnitDir(env)
	if err != nil {
		return nil, err
	}
	return systemd.Service{Dir: dir, Run: run}, nil
}
