package cli

import (
	"fmt"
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
		Short: "Run the day's pipeline: collect, look up changes, push, write the report",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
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
			l, err := pipeline.Lock(paths.State)
			if err != nil {
				return err
			}
			defer func() { _ = l.Close() }()
			started := time.Now()
			defer func() {
				if rerr := pipeline.RecordRun(paths.State, started, err); err == nil {
					err = rerr
				}
			}()
			lookup := pipeline.Lookup{Skip: true}
			if !skipLookup {
				if lookup, err = pipeline.NewLookup(cfg, time.Now()); err != nil {
					return err
				}
			}
			rep, err := pipeline.NewReporter(cfg)
			if err != nil {
				return err
			}
			s := store.New(paths, loc)
			d := &pipeline.Daily{
				Day:      day,
				Mode:     cfg.Pipeline.Mode,
				Store:    s,
				Lookup:   lookup,
				Reporter: rep,
				Log:      cmd.ErrOrStderr(),
				State:    paths.State,
			}
			if err := d.UseOutputs(cfg); err != nil {
				return err
			}
			if err := d.UseRemote(cfg); err != nil {
				return err
			}
			repo := logrepo.New(cfg.LogRepo, s, paths.State)
			a, err := pipeline.NewArchiver(cfg, repo, s)
			if err != nil {
				return err
			}
			if zip, ok := a.Zip(day.Year()); ok {
				return fmt.Errorf("%d is archived in %s; its days can no longer run", day.Year(), zip)
			}
			a.Outputs = d.Outputs
			d.Archive = a.Auto
			d.Archived = a.Archived
			if err := d.UseLogRepo(repo); err != nil {
				return err
			}
			return d.Run(cmd.Context())
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "day to run, YYYY-MM-DD (default: today)")
	cmd.Flags().BoolVar(&skipLookup, "skip-lookup", false, "push without looking up merge and pull requests")
	return cmd
}
