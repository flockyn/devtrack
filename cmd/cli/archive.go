package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/archive"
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
			paths, err := platform.DefaultPaths()
			if err != nil {
				return err
			}
			l, err := pipeline.Lock(paths.State)
			if err != nil {
				return err
			}
			defer func() { _ = l.Close() }()
			outs, err := pipeline.NewOutputs(cfg, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			s := store.New(paths, loc)
			a, err := pipeline.NewArchiver(cfg, logrepo.New(cfg.LogRepo, s, paths.State), s, outs)
			if err != nil {
				return err
			}
			run := a.Run
			if dryRun {
				run = a.Plan
			}
			p, err := run(cmd.Context(), year, time.Now().In(loc))
			if errors.Is(err, archive.ErrArchived) {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "%d is already archived in %s\n", year, p.Zip)
				return err
			}
			if err != nil {
				return err
			}
			if dryRun {
				return printPlan(cmd.OutOrStdout(), p)
			}
			return printArchived(cmd.OutOrStdout(), p)
		},
	}
	cmd.Flags().IntVar(&year, "year", 0, "year to archive")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list what would be archived and removed, and change nothing")
	_ = cmd.MarkFlagRequired("year")
	return cmd
}

// printPlan writes what archiving would write, remove and delete.
func printPlan(w io.Writer, p archive.Plan) error {
	if len(p.Files) == 0 {
		_, err := fmt.Fprintf(w, "nothing to archive for %d\n", p.Year)
		return err
	}
	var b strings.Builder
	list := func(title string, items []string) {
		if len(items) > 0 {
			b.WriteString(title + ":\n  " + strings.Join(items, "\n  ") + "\n")
		}
	}
	list("would write "+p.Zip+" with", p.Files)
	list("would remove from the log repo", p.Remove)
	list("would delete the local events of", days(p.Local))
	_, err := io.WriteString(w, b.String())
	return err
}

// printArchived writes what archiving did.
func printArchived(w io.Writer, p archive.Plan) error {
	if len(p.Files) == 0 {
		_, err := fmt.Fprintf(w, "nothing to archive for %d\n", p.Year)
		return err
	}
	lines := []string{fmt.Sprintf("archived %d: %d files in %s", p.Year, len(p.Files), p.Zip)}
	if len(p.Remove) > 0 {
		lines = append(lines, fmt.Sprintf("removed %d files from the log repo", len(p.Remove)))
	}
	if len(p.Local) > 0 {
		lines = append(lines, fmt.Sprintf("deleted the local events of %d days", len(p.Local)))
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n")+"\n")
	return err
}

// days returns the dates of days.
func days(days []time.Time) []string {
	out := make([]string, len(days))
	for i, d := range days {
		out[i] = d.Format(time.DateOnly)
	}
	return out
}
