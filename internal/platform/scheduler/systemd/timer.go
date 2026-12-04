package systemd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// Unit file names.
const (
	ServiceName = "devtrack-daily.service"
	TimerName   = "devtrack-daily.timer"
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
	for name, b := range map[string][]byte{ServiceName: service, TimerName: timer} {
		if err := os.WriteFile(filepath.Join(t.Dir, name), b, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	if err := t.systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	return t.systemctl(ctx, "enable", "--now", TimerName)
}

func (t Timer) systemctl(ctx context.Context, args ...string) error {
	_, err := t.Run.Run(ctx, scheduler.Command{Name: "systemctl", Args: append([]string{"--user"}, args...)})
	return err
}
