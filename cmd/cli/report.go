package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

func newReportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Work with the report",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newReportPreviewCmd())
	return cmd
}

func newReportPreviewCmd() *cobra.Command {
	var date string
	cmd := &cobra.Command{
		Use:   "preview",
		Short: "Print the day's merged report section without writing or pushing it",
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
			now := time.Now()
			lookup, err := pipeline.NewLookup(cfg, now)
			if err != nil {
				return err
			}
			lookup.Deadline = now // a preview does not wait for a VPN
			d := &pipeline.Daily{Day: day, Store: store.New(paths, loc), Lookup: lookup}
			if err := runPreview(cmd.Context(), cfg, d); err != nil && !errors.Is(err, pipeline.ErrPartial) {
				return err
			}
			for _, n := range d.Found.Notes {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "lookup: note:", n)
			}
			if d.Summary.Fallback && len(d.Summary.Problems) > 0 {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "summary: using the plain list:", d.Summary.Problems)
			}
			_, err = cmd.OutOrStdout().Write(d.Summary.Section)
			return err
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "day to preview, YYYY-MM-DD (default: today)")
	return cmd
}

// runPreview runs d's stages up to the report merge with the reporter of
// cfg, writing and pushing nothing; d.Summary holds the merged section.
func runPreview(ctx context.Context, cfg *config.Config, d *pipeline.Daily) error {
	rep, err := pipeline.NewReporter(cfg)
	if err != nil {
		return err
	}
	d.Reporter, d.Log = rep, io.Discard
	return d.Run(ctx)
}
