package cli

import (
	"context"
	"errors"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// status is what status reports. The push and run fields are nil before the
// first push and the first daily run; NextRun is nil when nothing is scheduled.
type status struct {
	Today            int        `json:"today"`
	SinceLastPush    int        `json:"since_last_push"`
	LastPush         *time.Time `json:"last_push"`
	LastDailyRun     *time.Time `json:"last_daily_run"`
	LastDailyOutcome *string    `json:"last_daily_run_outcome"` // ok, partial or failed
	NextRun          *time.Time `json:"next_run"`
}

func newStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show what was recorded and when the daily run happens",
		Args:  cobra.NoArgs,
		RunE:  runStatus,
	}
	cmd.Flags().Bool(jsonFlag, false, "print the status as JSON")
	return cmd
}

func runStatus(cmd *cobra.Command, _ []string) error {
	n, err := openNotes(cmd)
	if err != nil {
		return err
	}
	today, err := n.store.Day(cmd.Context(), time.Now().In(n.loc))
	if err != nil {
		return err
	}
	paths, err := platform.DefaultPaths()
	if err != nil {
		return err
	}
	st := status{Today: len(today)}
	pushText := "nothing pushed yet"
	pushed, err := logrepo.LastPush(paths.State)
	if err != nil {
		return err
	}
	if !pushed.IsZero() {
		pushed = pushed.In(n.loc)
		st.LastPush = &pushed
		pushText = "pushed " + pushed.Format(shownTime)
	}
	if st.SinceLastPush, err = countSince(cmd.Context(), n, pushed); err != nil {
		return err
	}
	runText := "never"
	last, err := pipeline.ReadLastRun(paths.State)
	if err != nil {
		return err
	}
	if !last.At.IsZero() {
		at := last.At.In(n.loc)
		st.LastDailyRun, st.LastDailyOutcome = &at, &last.Outcome
		runText = at.Format(shownTime) + " (" + last.Outcome + ")"
	}
	next, nextText, err := nextRun(cmd.Context(), n)
	if err != nil {
		return err
	}
	st.NextRun = next
	if asJSON, _ := cmd.Flags().GetBool(jsonFlag); asJSON {
		return writeJSON(cmd.OutOrStdout(), st)
	}
	p := &printer{w: cmd.OutOrStdout()}
	p.printf("Events today:       %d\n", st.Today)
	p.printf("Since last push:    %d (%s)\n", st.SinceLastPush, pushText)
	p.printf("Last daily run:     %s\n", runText)
	p.printf("Next scheduled run: %s\n", nextText)
	return p.err
}

// shownTime is how status shows the last push and the last daily run.
const shownTime = "2006-01-02 15:04"

// countSince returns how many events were recorded for a time from the
// second of since on, as event times may be whole seconds.
func countSince(ctx context.Context, n *notes, since time.Time) (int, error) {
	all, err := n.store.Find(ctx, "")
	if err != nil {
		return 0, err
	}
	since = since.Truncate(time.Second)
	count := 0
	for _, e := range all {
		if !e.Time.Before(since) {
			count++
		}
	}
	return count, nil
}

// nextRun returns when the registered daily run happens next, as a time and
// as text; the time is nil when nothing is scheduled.
func nextRun(ctx context.Context, n *notes) (*time.Time, string, error) {
	s, err := newScheduler(ctx)
	if errors.Is(err, scheduler.ErrUnsupported) {
		return nil, "not scheduled", nil
	}
	if err != nil {
		return nil, "", err
	}
	installed, err := s.Installed(ctx)
	if err != nil || !installed {
		return nil, "not scheduled; run devtrack install", err
	}
	sched := scheduler.Schedule{Days: n.schedule.Days, Time: n.schedule.Time, Location: n.loc}
	at, err := sched.Next(time.Now())
	if err != nil {
		return nil, "", err
	}
	return &at, at.Format("Mon 2006-01-02 15:04 MST") + " (" + s.Name() + ")", nil
}
