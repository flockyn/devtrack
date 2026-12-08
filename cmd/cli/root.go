// Package cli builds the devtrack command tree. Commands stay thin: they parse
// flags and arguments, then call into internal packages.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
)

// NewRootCmd returns the root command for the given build version.
func NewRootCmd(version string) *cobra.Command {
	root := &cobra.Command{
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
			if up, _ := cmd.Flags().GetBool(updateFlag); up {
				return runUpdate(cmd, false)
			}
			if noTUI, _ := cmd.Flags().GetBool(noTUIFlag); noTUI || !stdoutIsTerminal(cmd.OutOrStdout()) {
				return cmd.Help()
			}
			return openTUI(cmd, version)
		},
	}
	root.Flags().Bool(updateFlag, false, "same as devtrack update")
	root.Flags().Bool(noTUIFlag, false, "print this help instead of opening the terminal UI")
	root.PersistentFlags().String(configFlag, "", "config file (default: the platform config directory)")
	root.AddCommand(newInitCmd(), newConfigCmd(), newAddCmd(), newListCmd(), newRmCmd(), newDiffsCmd())
	root.AddCommand(newInstallCmd(), newUninstallCmd(), newHookCmd(), newDoctorCmd(), newStatusCmd())
	root.AddCommand(newDailyCmd(), newArchiveCmd(), newReportCmd(), newBotCmd(), newConvertCmd(), newAuthCmd(), newUpdateCmd())
	return root
}

const (
	configFlag = "config"
	updateFlag = "update"
	noTUIFlag  = "no-tui"
)

// configPath returns the --config path, or the config file in the default
// config directory, and whether that file exists.
func configPath(cmd *cobra.Command) (path string, found bool, err error) {
	if path, _ = cmd.Flags().GetString(configFlag); path != "" {
		_, err := os.Stat(path)
		return path, err == nil, nil
	}
	paths, err := platform.DefaultPaths()
	if err != nil {
		return "", false, err
	}
	return paths.ConfigFile()
}

// Execute runs the root command and returns the process exit code.
func Execute(version string) int {
	removeOldBinary(runtime.GOOS)
	err := NewRootCmd(version).ExecuteContext(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "devtrack:", err)
	}
	return exitCode(err)
}

// exitCode returns the process exit code for err: 0 for none, 2 when a run
// only partly failed, 1 for any other error.
func exitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, pipeline.ErrPartial):
		return 2
	default:
		return 1
	}
}
