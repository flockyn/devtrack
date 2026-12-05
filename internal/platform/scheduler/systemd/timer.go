package systemd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// Unit file names.
const (
	serviceName = "devtrack-daily.service"
	timerName   = "devtrack-daily.timer"
)

// Timer schedules the daily run with a systemd user timer.
type Timer struct {
	Dir string           // the user unit directory, such as ~/.config/systemd/user
	Run scheduler.Runner // runs systemctl
}

// Install writes the units and enables the timer.
func (t Timer) Install(ctx context.Context, s scheduler.Schedule) error {
	service, timer, err := Units(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.Dir, 0o755); err != nil {
		return fmt.Errorf("create unit directory: %w", err)
	}
	for name, b := range map[string][]byte{serviceName: service, timerName: timer} {
		if err := os.WriteFile(filepath.Join(t.Dir, name), b, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	if err := t.systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	return t.systemctl(ctx, "enable", "--now", timerName)
}

func (t Timer) systemctl(ctx context.Context, args ...string) error {
	return runSystemctl(ctx, t.Run, args...)
}

// runSystemctl runs systemctl --user with args.
func runSystemctl(ctx context.Context, run scheduler.Runner, args ...string) error {
	_, err := run.Run(ctx, scheduler.Command{Name: "systemctl", Args: append([]string{"--user"}, args...)})
	return err
}

// Remove disables the timer and deletes the units.
func (t Timer) Remove(ctx context.Context) error {
	if installed, err := t.Installed(ctx); err != nil || !installed {
		return err
	}
	if err := t.systemctl(ctx, "disable", "--now", timerName); err != nil {
		return err
	}
	for _, name := range []string{timerName, serviceName} {
		if err := os.Remove(filepath.Join(t.Dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}
	return t.systemctl(ctx, "daemon-reload")
}

// Installed reports whether the timer unit exists.
func (t Timer) Installed(context.Context) (bool, error) {
	_, err := os.Stat(filepath.Join(t.Dir, timerName))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for %s: %w", timerName, err)
	}
	return true, nil
}

// Name says where the run is registered.
func (Timer) Name() string { return "the systemd user timer " + timerName }
