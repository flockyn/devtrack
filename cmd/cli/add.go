package cli

import (
	"time"

	"github.com/spf13/cobra"
)

type addOptions struct {
	kind      string
	timeRange string
	project   string
	date      string
}

func newAddCmd() *cobra.Command {
	o := &addOptions{}
	cmd := &cobra.Command{
		Use:   `add "<text>"`,
		Short: "Add a manual entry: work, a meeting, a blocker or a next step",
		RunE: func(cmd *cobra.Command, args []string) error {
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.kind, "kind", "", "work, meeting, blocker or next (default: from the text, else work)")
	f.StringVar(&o.timeRange, "time", "", "time range, such as 09:00-18:00")
	f.StringVar(&o.project, "project", "", "repo or alias the entry belongs to")
	f.StringVar(&o.date, "date", "", "day of the entry, YYYY-MM-DD (default: today)")
	return cmd
}

// dayTime returns the current time in loc, moved to date when one is given.
func dayTime(date string, loc *time.Location) (time.Time, error) {
	return time.Time{}, nil
}
