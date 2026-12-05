package cli

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"
	"golang.org/x/mod/semver"

	"github.com/flockyn/devtrack/internal/update"
)

// updateURLEnv overrides the releases API URL; tests point it at a fake server.
const updateURLEnv = "DEVTRACK_UPDATE_URL"

const updateURL = "https://api.github.com/repos/flockyn/devtrack"

// executable returns the running binary; tests replace it.
var executable = os.Executable

func newUpdateCmd() *cobra.Command {
	var major bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update devtrack to the newest release in its major version",
		Long: `Downloads the newest release in the installed major version, checks it against
the release's checksums.txt and replaces the binary in place, so the Git hooks
keep calling it. --major also takes a newer major version. A prerelease build
also takes prereleases. Set GITHUB_TOKEN to raise GitHub's rate limit.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runUpdate(cmd, major)
		},
	}
	cmd.Flags().BoolVar(&major, "major", false, "also update to a newer major version")
	return cmd
}

func runUpdate(cmd *cobra.Command, major bool) error {
	exe, err := runningBinary()
	if err != nil {
		return err
	}
	api := os.Getenv(updateURLEnv)
	if api == "" {
		api = updateURL
	}
	res, err := update.Updater{
		API: api, Token: os.Getenv("GITHUB_TOKEN"), Current: cmd.Root().Version, Major: major,
		Exe: exe, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
	}.Run(cmd.Context())
	if err != nil {
		return err
	}
	p := &printer{w: cmd.OutOrStdout()}
	switch {
	case res.Manager != "":
		p.printf("A package manager installed devtrack; update it with: %s\n", res.Manager)
	case res.From != res.To:
		p.printf("Updated devtrack from %s to %s\n", res.From, res.To)
	case major:
		p.printf("devtrack %s is the newest release\n", res.From)
	default:
		p.printf("devtrack %s is the newest %s release; devtrack update --major also takes a newer major\n",
			res.From, semver.Major(res.From))
	}
	return p.err
}

// removeOldBinary removes the binary an update moved aside on Windows.
func removeOldBinary(goos string) {
	if goos != "windows" {
		return
	}
	if exe, err := runningBinary(); err == nil {
		update.RemoveOld(exe)
	}
}

// runningBinary returns the running binary with symbolic links resolved,
// the file an update replaces; binaryPath keeps the link the hooks call.
func runningBinary() (string, error) {
	exe, err := executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}
