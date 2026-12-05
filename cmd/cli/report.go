package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/report"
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
			evs, err := store.New(paths, loc).Day(cmd.Context(), day)
			if err != nil {
				return err
			}
			m, err := pipeline.NewMerger(cfg)
			if err != nil {
				return err
			}
			doc, err := readReport(cfg.LogRepo.Path, cfg.Report.Filename, day)
			if err != nil {
				return err
			}
			now := time.Now()
			lookup, err := pipeline.NewLookup(cfg, now)
			if err != nil {
				return err
			}
			lookup.Deadline = now // a preview does not wait for a VPN
			found, err := lookup.Run(cmd.Context(), day, evs)
			if err != nil {
				found.Notes = append(found.Notes, "lookup failed: "+err.Error())
			}
			for _, n := range found.Notes {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "lookup: note:", n)
			}
			merged, err := m.Merge(cmd.Context(), doc, pipeline.BuildDay(day, evs, found.Changes))
			if err != nil {
				return err
			}
			if merged.Fallback && len(merged.Problems) > 0 {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "summary: using the plain list:", merged.Problems)
			}
			_, err = cmd.OutOrStdout().Write(merged.Section)
			return err
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "day to preview, YYYY-MM-DD (default: today)")
	return cmd
}

// readReport returns the report file holding day in the log repo, or nil
// when it does not exist yet.
func readReport(repo, pattern string, day time.Time) ([]byte, error) {
	dir, err := platform.ExpandHome(repo, platform.SystemEnv().Home)
	if err != nil {
		return nil, fmt.Errorf("log_repo.path %w", err)
	}
	name, err := report.RenderFilename(pattern, day)
	if err != nil {
		return nil, err
	}
	doc, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return doc, err
}
