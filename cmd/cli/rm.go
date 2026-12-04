package cli

import "github.com/spf13/cobra"

func newRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "Remove a manual entry by the id that list shows",
		Args:  cobra.ExactArgs(1),
		RunE: func(*cobra.Command, []string) error {
			return nil
		},
	}
}
