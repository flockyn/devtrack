package launchd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// label names the agent; the plist file is label + ".plist".
const label = "com.github.flockyn.devtrack.daily"

// Agent schedules the daily run with a launchd user agent.
type Agent struct {
	Dir   string           // the LaunchAgents directory, such as ~/Library/LaunchAgents
	Logs  string           // where the run's output goes, the state directory
	UID   int              // the user whose gui domain loads the agent
	Local *time.Location   // the zone launchd runs in; nil means time.Local
	Run   scheduler.Runner // runs launchctl
}

// Install writes the plist and loads the agent, unloading an earlier one first.
func (a Agent) Install(ctx context.Context, s scheduler.Schedule) error {
	plist, err := a.Plist(s)
	if err != nil {
		return err
	}
	for _, dir := range []string{a.Dir, a.Logs} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	if err := a.unload(ctx); err != nil {
		return err
	}
	if err := os.WriteFile(a.path(), plist, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", a.path(), err)
	}
	return a.launchctl(ctx, "bootstrap", a.domain(), a.path())
}

// unload boots the agent out of the user's domain; it is fine if it is not loaded.
func (a Agent) unload(ctx context.Context) error {
	return unload(ctx, a.Run, domain(a.UID)+"/"+label)
}

func (a Agent) launchctl(ctx context.Context, args ...string) error {
	return runLaunchctl(ctx, a.Run, args...)
}

// domain is the user's GUI launchd domain, such as gui/501.
func (a Agent) domain() string { return domain(a.UID) }

// unload boots the agent target, such as gui/501/<label>, out of its domain;
// it is fine if it is not loaded.
func unload(ctx context.Context, run scheduler.Runner, target string) error {
	err := runLaunchctl(ctx, run, "bootout", target)
	if err != nil && (strings.Contains(err.Error(), "No such process") ||
		strings.Contains(err.Error(), "Could not find specified service")) {
		return nil
	}
	return err
}

func runLaunchctl(ctx context.Context, run scheduler.Runner, args ...string) error {
	_, err := run.Run(ctx, scheduler.Command{Name: "launchctl", Args: args})
	return err
}

// domain is uid's GUI launchd domain, such as gui/501.
func domain(uid int) string { return "gui/" + strconv.Itoa(uid) }

func (a Agent) path() string { return filepath.Join(a.Dir, label+".plist") }

// Installed reports whether the agent's plist exists.
func (a Agent) Installed(context.Context) (bool, error) {
	_, err := os.Stat(a.path())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for %s: %w", a.path(), err)
	}
	return true, nil
}

// Remove unloads the agent and deletes its plist; it does nothing when there is none.
func (a Agent) Remove(ctx context.Context) error {
	if installed, err := a.Installed(ctx); err != nil || !installed {
		return err
	}
	if err := a.unload(ctx); err != nil {
		return err
	}
	if err := os.Remove(a.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", a.path(), err)
	}
	return nil
}

// Name says where the run is registered.
func (Agent) Name() string { return "the launchd agent " + label }
