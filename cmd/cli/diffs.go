package cli

import (
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
)

func newDiffsCmd() *cobra.Command {
	var date string
	cmd := &cobra.Command{
		Use:   "diffs",
		Short: "Show a day's recorded commit changes as the push sends them",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			n, err := openNotes(cmd)
			if err != nil {
				return err
			}
			day, err := dayTime(date, n.loc)
			if err != nil {
				return err
			}
			evs, err := n.store.Day(cmd.Context(), day)
			if err != nil {
				return err
			}
			rs, err := n.store.Diffs(cmd.Context(), day)
			if err != nil {
				return err
			}
			missing := unrecorded(evs, rs)
			if len(rs) == 0 && len(missing) == 0 {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "No commits on %s\n", day.Format(time.DateOnly))
				return err
			}
			return writeDiffs(cmd.OutOrStdout(), rs, missing)
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "day to show, YYYY-MM-DD (default: today)")
	return cmd
}

// repoCount is a repo and a number of its commits.
type repoCount struct {
	repo  string
	count int
}

// unrecorded returns, per repo in order, how many of the commits in evs
// have no record in rs.
func unrecorded(evs []event.Event, rs []diffs.Record) []repoCount {
	var out []repoCount
	var seen []string
	for _, e := range evs {
		if e.Type != event.Commit || e.Repo == "" || slices.Contains(seen, e.Repo+" "+e.SHA) {
			continue
		}
		seen = append(seen, e.Repo+" "+e.SHA)
		if slices.ContainsFunc(rs, func(r diffs.Record) bool { return r.Repo == e.Repo && r.SHA == e.SHA[:min(len(e.SHA), 7)] }) {
			continue
		}
		i := slices.IndexFunc(out, func(c repoCount) bool { return c.repo == e.Repo })
		if i < 0 {
			out = append(out, repoCount{repo: e.Repo})
			i = len(out) - 1
		}
		out[i].count++
	}
	return out
}

// writeDiffs writes rs as the push sends them, then the mode of each and
// why, then the repos with commits that have no record.
func writeDiffs(w io.Writer, rs []diffs.Record, missing []repoCount) error {
	for _, r := range rs {
		r.Why = ""
		_, _ = w.Write(diffs.Encode(r))
	}
	_, _ = fmt.Fprintln(w)
	for _, r := range rs {
		_, _ = fmt.Fprintf(w, "%s %s: %s, by %s\n", r.Repo, r.SHA, r.Mode, r.Why)
	}
	for _, m := range missing {
		commits := "commits"
		if m.count == 1 {
			commits = "commit"
		}
		_, err := fmt.Fprintf(w, "%s: no records for %d %s: diffs off, or the capture failed (see the hook log)\n", m.repo, m.count, commits)
		if err != nil {
			return err
		}
	}
	return nil
}
