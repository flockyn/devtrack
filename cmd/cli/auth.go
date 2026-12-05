package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/plugin/output/gdrive"
)

func newAuthCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Sign in to an output that needs it",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "gdrive",
		Short: "Sign in to Google Drive for the gdrive output",
		Long: `Opens Google's sign-in page for the gdrive output's OAuth client and keeps
the refresh token in the state directory, readable only by you. DevTrack
asks only for the files it makes (the drive.file scope).`,
		Args: cobra.NoArgs,
		RunE: runAuthGDrive,
	})
	return cmd
}

// signInTimeout is how long auth waits for the browser.
const signInTimeout = 5 * time.Minute

func runAuthGDrive(cmd *cobra.Command, _ []string) error {
	_, cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}
	s := outputOfType(cfg, "gdrive")
	if s == nil {
		return errors.New("no Google Drive output; add an [[outputs]] section with type gdrive")
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), signInTimeout)
	defer cancel()
	out := cmd.OutOrStdout()
	err = gdrive.Authorize(ctx, s, func(url string) error {
		_, err := fmt.Fprintf(out, "Sign in to Google Drive in your browser; if it did not open, visit:\n%s\n", url)
		_ = openBrowser(url)
		return err
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Signed in to Google Drive.")
	return err
}

// openBrowser opens url in the default browser.
var openBrowser = func(url string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", url)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	return c.Start()
}
