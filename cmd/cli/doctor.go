package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/gitx"
	"github.com/flockyn/devtrack/internal/hooks"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

// Check outcomes. Only a failed check makes doctor exit non-zero.
const (
	checkPass = "pass"
	checkWarn = "warn"
	checkFail = "fail"
)

// check is the outcome of one doctor check, with the fix when it is not a pass.
type check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// doctor runs the checks and keeps what later checks need.
type doctor struct {
	cmd    *cobra.Command
	in     hooks.Installer
	paths  platform.Paths
	path   string         // the config file
	cfg    *config.Config // nil when the config did not load
	checks []check
}

func newDoctorCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check the config, Git, the hooks and the event store",
		Long: `Runs every check and lists each one as pass, warn or fail, with a fix for
each problem, and explains any config change that a config written for an
earlier 0.x version needs. Exits non-zero when any check fails.`,
		Args: cobra.NoArgs,
		RunE: runDoctor,
	}
	cmd.Flags().Bool(jsonFlag, false, "print the checks as JSON")
	return cmd
}

const jsonFlag = "json"

func runDoctor(cmd *cobra.Command, _ []string) error {
	in, paths, err := newInstaller()
	if err != nil {
		return err
	}
	d := &doctor{cmd: cmd, in: in, paths: paths}
	d.checkConfig()
	d.checkGit()
	d.checkIncludeIf()
	d.checkHooks()
	d.checkManagers()
	d.checkStore()
	d.checkClock()
	failed := d.err()
	if asJSON, _ := cmd.Flags().GetBool(jsonFlag); asJSON {
		err = writeJSON(cmd.OutOrStdout(), struct {
			OK     bool    `json:"ok"`
			Checks []check `json:"checks"`
		}{OK: failed == nil, Checks: d.checks})
	} else {
		err = writeChecks(cmd.OutOrStdout(), d.checks)
	}
	if err != nil {
		return err
	}
	return failed
}

func (d *doctor) pass(name, detail string) {
	d.checks = append(d.checks, check{Name: name, Status: checkPass, Detail: detail})
}

func (d *doctor) warn(name, detail, fix string) {
	d.checks = append(d.checks, check{Name: name, Status: checkWarn, Detail: detail, Fix: fix})
}

func (d *doctor) fail(name, detail, fix string) {
	d.checks = append(d.checks, check{Name: name, Status: checkFail, Detail: detail, Fix: fix})
}

// err returns an error counting the failed checks, or nil when none failed.
func (d *doctor) err() error {
	failed := 0
	for _, c := range d.checks {
		if c.Status == checkFail {
			failed++
		}
	}
	if failed == 0 {
		return nil
	}
	return fmt.Errorf("%d of %d checks failed", failed, len(d.checks))
}

// checkConfig checks that the config file exists, parses and is owner-only,
// and explains each change a config from an earlier 0.x version needs.
func (d *doctor) checkConfig() {
	path, found, err := configPath(d.cmd)
	if err != nil {
		d.fail("config", err.Error(), "")
		return
	}
	d.path = path
	if !found {
		d.fail("config", "no config file at "+path, "run \"devtrack init\" to create one")
		return
	}
	data, err := os.ReadFile(path)
	if err == nil {
		d.cfg, err = config.Parse(path, data)
	}
	if err != nil {
		d.fail("config", err.Error(), "edit "+path+", then run \"devtrack config validate\"")
	} else {
		d.pass("config", path+" is valid")
	}
	for _, u := range config.Upgrades(data) {
		d.warn("config upgrade", u.Detail, u.Fix)
	}
	err = platform.CheckPrivateFile(path)
	var insecure *platform.InsecureFileError
	switch {
	case errors.As(err, &insecure):
		d.fail("config permissions", insecure.Path+" "+insecure.Problem, insecure.Fix)
	case err != nil:
		d.fail("config permissions", err.Error(), "")
	default:
		d.pass("config permissions", "only you can read "+path)
	}
}

// checkGit checks that git runs and is recent enough for includeIf.
func (d *doctor) checkGit() {
	const fix = "install Git 2.13 or later"
	v, err := gitx.Version(d.cmd.Context())
	if err != nil {
		d.fail("git", err.Error(), fix)
		return
	}
	ok, err := gitx.VersionAtLeast(v, 2, 13)
	switch {
	case err != nil:
		d.fail("git", err.Error(), fix)
	case !ok:
		d.fail("git", "version "+v+" is too old for includeIf", fix)
	default:
		d.pass("git", "version "+v+"; 2.13 or later is needed")
	}
}

// roots returns the configured roots, or adds a skipped check named name and
// returns false when the config did not load.
func (d *doctor) roots(name string) ([]string, bool) {
	if d.cfg == nil {
		d.warn(name, "skipped; the config did not load", "")
		return nil, false
	}
	return d.cfg.Collect.Roots, true
}

// checkIncludeIf checks that the global Git config includes the hooks for every root.
func (d *doctor) checkIncludeIf() {
	roots, ok := d.roots("includeIf")
	if !ok {
		return
	}
	if len(roots) == 0 {
		d.fail("includeIf", "collect.roots is empty", "add the folders that hold your repositories to "+
			"collect.roots in "+d.path+", then run \"devtrack install\"")
		return
	}
	missing, err := d.in.Missing(roots)
	switch {
	case err != nil:
		d.fail("includeIf", err.Error(), "")
	case len(missing) > 0:
		d.fail("includeIf", fmt.Sprintf(`missing in %s for "%s"`, d.in.GlobalConfig,
			strings.Join(missing, `", "`)), "run \"devtrack install\"")
	default:
		d.pass("includeIf", "every root is included in "+d.in.GlobalConfig)
	}
}

// checkHooks checks that the hook shims call the running binary.
func (d *doctor) checkHooks() {
	const fix = "run \"devtrack install\""
	called, err := d.in.ShimBinary()
	if errors.Is(err, hooks.ErrNotInstalled) {
		d.fail("hooks", "none in "+d.in.HooksDir(), fix)
		return
	}
	if err != nil {
		d.fail("hooks", err.Error(), fix)
		return
	}
	binary, err := binaryPath()
	switch {
	case err != nil:
		d.fail("hooks", err.Error(), "")
	case called != filepath.ToSlash(binary):
		d.fail("hooks", "they call "+called+", not "+filepath.ToSlash(binary),
			fix+" to point them at this binary")
	default:
		d.pass("hooks", "they call "+called)
	}
}

// checkManagers warns about each hook manager used under the roots.
func (d *doctor) checkManagers() {
	roots, ok := d.roots("hook managers")
	if !ok {
		return
	}
	found := d.in.FindManagers(roots)
	for _, f := range found {
		d.warn("hook managers", f.Manager.Name+" in "+f.Repo+": "+f.Manager.Note, "")
	}
	if len(found) == 0 {
		d.pass("hook managers", "none under the roots")
	}
}

// checkStore checks that events can be written.
func (d *doctor) checkStore() {
	err := store.New(d.paths, nil).CheckWritable(d.cmd.Context())
	if err != nil {
		d.fail("store", err.Error(), "make sure "+d.paths.Data+" and "+d.paths.State+
			" are directories you can write to")
		return
	}
	d.pass("store", filepath.Join(d.paths.Data, store.EventsDir)+" is writable")
}

// clockSkew is how far past now the store's last write may be before doctor
// warns that the clock is behind.
const clockSkew = time.Minute

// checkClock shows the time in the configured zone and warns when the store
// was written later than now.
func (d *doctor) checkClock() {
	loc, zone := time.Local, "the system time zone"
	if d.cfg != nil && d.cfg.Timezone != "" {
		loc, _ = d.cfg.Location() // a loaded config has a valid zone
		zone = d.cfg.Timezone
	}
	now := time.Now().In(loc)
	last, err := store.New(d.paths, loc).LastWrite(d.cmd.Context())
	switch {
	case err != nil:
		d.warn("clock", "cannot read the store: "+err.Error(), "")
	case last.After(now.Add(clockSkew)):
		d.warn("clock", fmt.Sprintf("events were written at %s, later than now (%s); "+
			"the system clock may be behind", last.In(loc).Format(clockLayout), now.Format(clockLayout)),
			"set the system clock, such as by turning on network time")
	default:
		d.pass("clock", "now "+now.Format(clockLayout)+" in "+zone)
	}
}

// clockLayout formats times in doctor's clock check.
const clockLayout = "2006-01-02 15:04 -0700"

// writeJSON writes v as indented JSON.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// writeChecks writes one line per check, then its fix on the next line.
func writeChecks(w io.Writer, checks []check) error {
	p := &printer{w: w}
	for _, c := range checks {
		p.printf("[%s] %s: %s\n", c.Status, c.Name, c.Detail)
		if c.Fix != "" {
			p.printf("       fix: %s\n", c.Fix)
		}
	}
	return p.err
}
