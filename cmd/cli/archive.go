package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/archive"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

func newArchiveCmd() *cobra.Command {
	var year int
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "archive",
		Short: "Zip a finished year of the log repo and remove the originals",
		Long: `Zip a finished year of the log repo and remove the originals. It first
pushes the local days the log repo does not have yet, as daily would; the
dry run pushes nothing.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, cfg, err := loadConfig(cmd)
			if err != nil {
				return err
			}
			loc, err := cfg.Location()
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
			s := store.New(paths, loc)
			repo := logrepo.New(cfg.LogRepo, s, paths.State)
			a, err := pipeline.NewArchiver(cfg, repo, s)
			if err != nil {
				return err
			}
			if a.Outputs, err = pipeline.NewOutputs(cfg, cmd.ErrOrStderr()); err != nil {
				return err
			}
			now := time.Now().In(loc)
			run, show := a.Run, archived
			if dryRun {
				run, show = a.Plan, planned
			} else if err := useSettings(cfg, repo); err != nil {
				return err
			} else if err := repo.Sync(cmd.Context(), now); err != nil { // so the zip holds every local day
				return err
			}
			p, err := run(cmd.Context(), year, now)
			out := cmd.OutOrStdout()
			switch {
			case errors.Is(err, archive.ErrArchived):
				_, err = fmt.Fprintf(out, "%d is already archived in %s\n", year, p.Zip)
			case err == nil && len(p.Files) == 0:
				_, err = fmt.Fprintf(out, "nothing to archive for %d\n", year)
			case err == nil:
				_, err = io.WriteString(out, show(p))
			}
			return err
		},
	}
	cmd.Flags().IntVar(&year, "year", 0, "year to archive")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list what would be archived and removed, and change nothing")
	_ = cmd.MarkFlagRequired("year")
	return cmd
}

// useSettings gives repo the settings that daily publishes with the events.
func useSettings(cfg *config.Config, repo *logrepo.Repo) error {
	rep, err := pipeline.NewReporter(cfg)
	if err != nil {
		return err
	}
	repo.Settings, err = rep.Settings()
	return err
}

// planned says what archiving would write, remove and delete.
func planned(p archive.Plan) string {
	var b strings.Builder
	list := func(title string, items []string) {
		if len(items) > 0 {
			b.WriteString(title + ":\n  " + strings.Join(items, "\n  ") + "\n")
		}
	}
	list("would write "+p.Zip+" with", p.Files)
	list("would remove from the log repo", p.Remove)
	list("would delete the local events of", days(p.Local))
	return b.String()
}

// archived says what archiving did.
func archived(p archive.Plan) string {
	lines := []string{fmt.Sprintf("archived %d: %d files in %s", p.Year, len(p.Files), p.Zip)}
	if len(p.Remove) > 0 {
		lines = append(lines, fmt.Sprintf("removed %d files from the log repo", len(p.Remove)))
	}
	if len(p.Local) > 0 {
		lines = append(lines, fmt.Sprintf("deleted the local events of %d days", len(p.Local)))
	}
	return strings.Join(lines, "\n") + "\n"
}

// days returns the dates of days.
func days(days []time.Time) []string {
	out := make([]string, len(days))
	for i, d := range days {
		out[i] = d.Format(time.DateOnly)
	}
	return out
}
