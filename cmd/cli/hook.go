package cli

import (
	"time"

	"github.com/spf13/cobra"
)

// hookBudget is the longest a hook run may take.
var hookBudget = 2 * time.Second

// hookLogLimit is the size past which the hook error log starts over.
const hookLogLimit = 1 << 20

func newHookCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "hook <name> [args...]",
		Short:              "Record a Git hook run; called by the hook shims",
		Hidden:             true,
		DisableFlagParsing: true,
		RunE: func(*cobra.Command, []string) error {
			return nil
		},
	}
}
