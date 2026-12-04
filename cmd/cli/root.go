// Package cli builds the devtrack command tree. Commands stay thin: they parse
// flags and arguments, then call into internal packages.
package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// NewRootCmd returns the root command for the given build version.
func NewRootCmd(version string) *cobra.Command {
	return &cobra.Command{
		Use:   "devtrack",
		Short: "Turn your Git activity into a written work log",
		Long: `DevTrack records your Git activity through hooks, looks up the related merge
and pull requests once a day, and has an AI merge the day into a work log in a
Git repository you own.`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
}

// Execute runs the root command and returns the process exit code.
func Execute(version string) int {
	if err := NewRootCmd(version).ExecuteContext(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "devtrack:", err)
		return 1
	}
	return 0
}
