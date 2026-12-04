package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/hooks"
)

func newInstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Add the Git hooks to every repository under collect.roots",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return nil },
	}
}

func newUninstallCmd() *cobra.Command {
	var keepData bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove what install added to the global Git config, and the hooks",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return nil },
	}
	cmd.Flags().BoolVar(&keepData, "keep-data", true, "keep recorded events; --keep-data=false deletes them")
	return cmd
}

func printInstall(w io.Writer, in hooks.Installer, res hooks.Result) error {
	return nil
}

// binaryPath returns the absolute path devtrack was started by, keeping a
// package manager's stable link rather than the versioned file behind it.
func binaryPath() (string, error) {
	return "", nil
}

// installPrinter writes lines and keeps the first error.
type installPrinter struct {
	w   io.Writer
	err error
}

func (p *installPrinter) printf(format string, args ...any) {}
