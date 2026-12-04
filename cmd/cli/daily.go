package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

func newDailyCmd() *cobra.Command {
	var date string
	var skipLookup bool
	cmd := &cobra.Command{
		Use:   "daily",
		Short: "Run the day's pipeline: collect, look up changes, push to the log repo",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, cfg, err := loadConfig(cmd)
			if err != nil {
				return err
			}
			loc, err := cfg.Location()
			if err != nil {
				return err
			}
			day, err := dayTime(date, loc)
			if err != nil {
				return err
			}
			paths, err := platform.DefaultPaths()
			if err != nil {
				return err
			}
			unlock, err := lockDaily(paths.State)
			if err != nil {
				return err
			}
			defer unlock()
			lookup, err := pipeline.NewLookup(cfg, time.Now())
			if err != nil {
				return err
			}
			lookup.Skip = skipLookup
			s := store.New(paths, loc)
			d := &pipeline.Daily{
				Day:    day,
				Mode:   cfg.Pipeline.Mode,
				Store:  s,
				Lookup: lookup,
				Push:   logrepo.New(cfg.LogRepo, s, paths.State).Sync,
				Log:    cmd.ErrOrStderr(),
			}
			return d.Run(cmd.Context())
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "day to run, YYYY-MM-DD (default: today)")
	cmd.Flags().BoolVar(&skipLookup, "skip-lookup", false, "push without looking up merge and pull requests")
	return cmd
}

// lockDaily takes the lock that keeps a second daily run from starting, and
// returns its release func.
func lockDaily(state string) (func(), error) {
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	l, err := platform.TryLock(filepath.Join(state, "daily.lock"))
	if errors.Is(err, platform.ErrLocked) {
		return nil, errors.New("another daily run is in progress")
	}
	if err != nil {
		return nil, err
	}
	return func() { _ = l.Close() }, nil
}

// exitCode returns the process exit code for err: 0 for none, 2 when a run
// only partly failed, 1 for any other error.
func exitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, pipeline.ErrPartial):
		return 2
	default:
		return 1
	}
}
