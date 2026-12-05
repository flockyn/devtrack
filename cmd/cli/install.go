package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/gitx"
	"github.com/flockyn/devtrack/internal/hooks"
	"github.com/flockyn/devtrack/internal/platform"
)

func newInstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Add the Git hooks to every repository under collect.roots and schedule the daily run",
		Long: `Adds an includeIf section per root to the global Git config, pointing
core.hooksPath to DevTrack's hooks. Each hook first runs the one Git would run
without DevTrack and keeps its exit code. Then schedules devtrack daily on the
days and at the time in [schedule]: with a systemd user timer, or a crontab
line where systemd user sessions are not available. In local mode with a
Telegram output it also starts devtrack bot as a service that keeps running.
Run it again after moving the binary or changing [schedule].`,
		Args: cobra.NoArgs,
		RunE: runInstall,
	}
}

func newUninstallCmd() *cobra.Command {
	var keepData bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove what install added to the global Git config, the hooks, the schedule and the bot",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runUninstall(cmd, keepData)
		},
	}
	cmd.Flags().BoolVar(&keepData, "keep-data", true, "keep recorded events; --keep-data=false deletes them")
	return cmd
}

func runInstall(cmd *cobra.Command, _ []string) error {
	_, cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}
	in, _, err := newInstaller()
	if err != nil {
		return err
	}
	binary, err := binaryPath()
	if err != nil {
		return err
	}
	res, err := in.Install(cmd.Context(), cfg.Collect.Roots, binary)
	if err != nil {
		if errors.Is(err, hooks.ErrNoRoots) {
			return errors.New("collect.roots is empty; add the folders that hold your repositories")
		}
		return err
	}
	if err := printInstall(cmd.OutOrStdout(), in, res); err != nil {
		return err
	}
	if err := installSchedule(cmd, cfg, binary); err != nil {
		return err
	}
	return installBot(cmd, cfg, binary)
}

func printInstall(w io.Writer, in hooks.Installer, res hooks.Result) error {
	p := &printer{w: w}
	p.printf("Added to %s:\n", in.GlobalConfig)
	for _, c := range res.Conditions {
		p.printf("  includeIf %q\n", c)
	}
	p.printf("Hooks in %s call %s\n", in.HooksDir(), res.Binary)
	if res.Previous != "" {
		p.printf("They run the hooks in %s (core.hooksPath before DevTrack) first\n", res.Previous)
	}
	for _, f := range res.Findings {
		p.printf("%s in %s: %s\n", f.Manager.Name, f.Repo, f.Manager.Note)
	}
	return p.err
}

func runUninstall(cmd *cobra.Command, keepData bool) error {
	in, paths, err := newInstaller()
	if err != nil {
		return err
	}
	if err := in.Uninstall(); err != nil {
		return err
	}
	p := &printer{w: cmd.OutOrStdout()}
	p.printf("Removed DevTrack's hooks and its lines in %s\n", in.GlobalConfig)
	if err := removeSchedule(cmd.Context(), p); err != nil {
		return err
	}
	if err := removeBot(cmd.Context(), p); err != nil {
		return err
	}
	if keepData {
		p.printf("Kept recorded data in %s\n", paths.Data)
		return p.err
	}
	if err := paths.RemoveData(); err != nil {
		return err
	}
	p.printf("Deleted %s\n", paths.Data)
	return p.err
}

// newInstaller returns the hooks installer for the running system.
func newInstaller() (hooks.Installer, platform.Paths, error) {
	env := platform.SystemEnv()
	paths, err := platform.ResolvePaths(env)
	if err != nil {
		return hooks.Installer{}, platform.Paths{}, err
	}
	global, err := gitx.GlobalConfigPath(env)
	if err != nil {
		return hooks.Installer{}, platform.Paths{}, err
	}
	return hooks.Installer{
		Dir:          filepath.Join(paths.State, "git"),
		GlobalConfig: global,
		Home:         env.Home,
		FoldCase:     env.FoldsCase(),
	}, paths, nil
}

// binaryPath returns the absolute path devtrack was started by, keeping a
// package manager's stable link rather than the versioned file behind it.
func binaryPath() (string, error) {
	if p, err := exec.LookPath(os.Args[0]); err == nil {
		if abs, err := filepath.Abs(p); err == nil {
			return abs, nil
		}
	}
	return os.Executable()
}

// printer writes lines and keeps the first error.
type printer struct {
	w   io.Writer
	err error
}

func (p *printer) printf(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, args...)
	}
}
