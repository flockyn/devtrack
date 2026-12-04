package cli

import (
	"context"
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// newScheduler returns the scheduler backend for the running system.
var newScheduler = func(ctx context.Context) (scheduler.Scheduler, error) {
	return platform.NewScheduler(ctx, platform.SystemEnv(), scheduler.Exec{})
}

// installSchedule registers the daily run, or says why it could not.
func installSchedule(cmd *cobra.Command, cfg *config.Config, binary string) error {
	p := &printer{w: cmd.OutOrStdout()}
	s, err := newScheduler(cmd.Context())
	if errors.Is(err, scheduler.ErrUnsupported) {
		p.printf("Not scheduled: %v; run devtrack daily yourself\n", err)
		return p.err
	}
	if err != nil {
		return err
	}
	loc, err := cfg.Location()
	if err != nil {
		return err
	}
	sched := scheduler.Schedule{Days: cfg.Schedule.Days, Time: cfg.Schedule.Time, Location: loc, Binary: binary}
	if err := s.Install(cmd.Context(), sched); err != nil {
		return err
	}
	p.printf("Scheduled devtrack daily with %s: %s at %s (%s)\n",
		s.Name(), strings.Join(sched.Days, ", "), sched.Time, loc)
	return p.err
}

// removeSchedule removes the daily run where this system can schedule it.
func removeSchedule(ctx context.Context, p *printer) error {
	s, err := newScheduler(ctx)
	if errors.Is(err, scheduler.ErrUnsupported) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.Remove(ctx); err != nil {
		return err
	}
	p.printf("Removed the daily run from %s\n", s.Name())
	return nil
}
