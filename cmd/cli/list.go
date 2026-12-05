package cli

import (
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/event"
)

// shortIDLen is the number of id characters list shows.
const shortIDLen = 8

func newListCmd() *cobra.Command {
	var date string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Show a day's manual entries and Git events with their ids",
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
			if len(evs) == 0 {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "No entries on %s\n", day.Format(time.DateOnly))
				return err
			}
			return writeEvents(cmd.OutOrStdout(), evs, n.loc)
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "day to show, YYYY-MM-DD (default: today)")
	return cmd
}

// writeEvents writes evs as a table of short id, time, kind and entry.
func writeEvents(w io.Writer, evs []event.Event, loc *time.Location) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tTIME\tKIND\tENTRY")
	for _, e := range evs {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", shortID(e.ID), e.When(loc), e.Label(), e.Describe())
	}
	return tw.Flush()
}

// shortID returns the leading characters of id that list shows.
func shortID(id string) string {
	return id[:min(len(id), shortIDLen)]
}
