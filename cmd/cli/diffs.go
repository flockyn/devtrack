package cli

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
)

// failedChanges starts the hook log's line of a commit whose changes the
// hook failed to record, before the commit's short SHA.
const failedChanges = "changes of "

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
			missing := unrecorded(evs, rs, failedCaptures())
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

// failedCaptures returns the short SHAs of the commits whose changes the
// hook log says failed to be recorded.
func failedCaptures() map[string]bool {
	failed := map[string]bool{}
	paths, err := platform.DefaultPaths()
	if err != nil {
		return failed
	}
	f, err := os.Open(filepath.Join(paths.State, hookLogName))
	if err != nil {
		return failed
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		_, rest, ok := strings.Cut(sc.Text(), ": "+failedChanges)
		if sha, _, ok2 := strings.Cut(rest, ":"); ok && ok2 {
			failed[sha] = true
		}
	}
	return failed
}

// repoCount is a repo and a number of its commits without a record, which
// failed to be recorded or not.
type repoCount struct {
	repo   string
	failed bool
	count  int
}

// unrecorded returns, per repo, how many of the commits in evs have
// no record in rs, those in failed apart from the others.
func unrecorded(evs []event.Event, rs []diffs.Record, failed map[string]bool) []repoCount {
	var out []repoCount
	seen := map[[2]string]bool{}
	for _, r := range rs {
		seen[[2]string{r.Repo, r.SHA}] = true
	}
	for _, e := range evs {
		sha := diffs.Short(e.SHA)
		key := [2]string{e.Repo, sha}
		if e.Type != event.Commit || e.Repo == "" || seen[key] {
			continue
		}
		seen[key] = true
		c := repoCount{repo: e.Repo, failed: failed[sha]}
		i := slices.IndexFunc(out, func(o repoCount) bool { return o.repo == c.repo && o.failed == c.failed })
		if i < 0 {
			out = append(out, c)
			i = len(out) - 1
		}
		out[i].count++
	}
	return out
}

// writeDiffs writes rs as the push sends them, then the mode of each and
// why, then the repos with commits that have no record and why.
func writeDiffs(w io.Writer, rs []diffs.Record, missing []repoCount) error {
	for _, r := range rs {
		_, _ = w.Write(diffs.Encode(r.Pushed()))
	}
	_, _ = fmt.Fprintln(w)
	for _, r := range rs {
		_, _ = fmt.Fprintf(w, "%s %s: %s, by %s\n", r.Repo, r.SHA, r.Mode, r.Why)
	}
	slices.SortStableFunc(missing, func(a, b repoCount) int {
		return cmp.Or(cmp.Compare(a.repo, b.repo), cmp.Compare(boolInt(a.failed), boolInt(b.failed)))
	})
	for _, m := range missing {
		what := "no record for 1 commit"
		if m.count != 1 {
			what = fmt.Sprintf("no records for %d commits", m.count)
		}
		why := "diffs off for this repo"
		if m.failed {
			why = "the capture failed (see the hook log)"
		}
		if _, err := fmt.Fprintf(w, "%s: %s: %s\n", m.repo, what, why); err != nil {
			return err
		}
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
