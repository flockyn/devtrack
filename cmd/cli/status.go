package cli

import (
	"time"

	"github.com/spf13/cobra"
)

// status is what status reports. The times are nil until the log repo sync
// and the scheduler record them.
type status struct {
	Today         int        `json:"today"`
	SinceLastPush int        `json:"since_last_push"`
	LastPush      *time.Time `json:"last_push"`
	LastDailyRun  *time.Time `json:"last_daily_run"`
	NextRun       *time.Time `json:"next_run"`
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
	all, err := n.store.Find(cmd.Context(), "")
	if err != nil {
		return err
	}
	st := status{Today: len(today), SinceLastPush: len(all)}
	if asJSON, _ := cmd.Flags().GetBool(jsonFlag); asJSON {
		return writeJSON(cmd.OutOrStdout(), st)
	}
	p := &printer{w: cmd.OutOrStdout()}
	p.printf("Events today:       %d\n", st.Today)
	p.printf("Since last push:    %d (nothing pushed yet)\n", st.SinceLastPush)
	p.printf("Last daily run:     never\n")
	p.printf("Next scheduled run: not scheduled\n")
	return p.err
}
