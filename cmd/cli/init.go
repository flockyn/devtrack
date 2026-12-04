package cli

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/config"
)

func newInitCmd() *cobra.Command {
	var noEdit bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Write a commented starter config, readable only by you, and open it in $EDITOR",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, found, err := configPath(cmd)
			if err != nil {
				return err
			}
			if found {
				return fmt.Errorf("%s already exists; edit it, or remove it to start over", path)
			}
			if err := config.WriteStarter(path); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s\n", path); err != nil {
				return err
			}
			if noEdit {
				return nil
			}
			return openEditor(cmd, path)
		},
	}
	cmd.Flags().BoolVar(&noEdit, "no-edit", false, "do not open the file in an editor")
	return cmd
}

func openEditor(cmd *cobra.Command, path string) error {
	if err := runEditor(cmd, path); err != nil {
		return fmt.Errorf("%w; edit it by hand, then run \"devtrack config validate\"", err)
	}
	return nil
}

// runEditor opens path in the user's editor and waits for it to exit.
func runEditor(cmd *cobra.Command, path string) error {
	args := editorCommand(os.LookupEnv, runtime.GOOS, path)
	editor := exec.CommandContext(cmd.Context(), args[0], args[1:]...)
	editor.Stdin, editor.Stdout, editor.Stderr = cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()
	if err := editor.Run(); err != nil {
		return fmt.Errorf("open %s in %s: %w", path, args[0], err)
	}
	return nil
}

// editorCommand returns the command line that opens path in $VISUAL or
// $EDITOR, falling back to vi, or notepad on Windows.
func editorCommand(lookup func(string) (string, bool), goos, path string) []string {
	for _, key := range []string{"VISUAL", "EDITOR"} {
		if v, _ := lookup(key); strings.TrimSpace(v) != "" {
			return append(strings.Fields(v), path)
		}
	}
	if goos == "windows" {
		return []string{"notepad", path}
	}
	return []string{"vi", path}
}
