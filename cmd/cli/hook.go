package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

// hookBudget is the longest a hook run may take.
var hookBudget = 2 * time.Second

// diffBudget is the longest the capture of a commit's changes may take,
// within hookBudget.
var diffBudget = time.Second

// hookLogLimit is the size past which the hook error log starts over.
const hookLogLimit = 1 << 20

// hookLogName is the hook error log's file name in the state dir.
const hookLogName = "hook.log"

func newHookCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "hook <name> [args...]",
		Short:              "Record a Git hook run; called by the hook shims",
		Hidden:             true,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			runHook(cmd, args)
			return nil
		},
	}
}

// runHook records the hook run args within hookBudget. It never fails: errors
// and panics go to the hook log in the state dir.
func runHook(cmd *cobra.Command, args []string) {
	paths, err := platform.DefaultPaths()
	if err != nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
		if err != nil {
			logHookError(paths.State, args, err)
		}
	}()
	err = recordHook(cmd, paths, args)
}

// recordHook appends the events of the hook run args in the current directory
// within hookBudget.
func recordHook(cmd *cobra.Command, paths platform.Paths, args []string) error {
	ctx, cancel := context.WithTimeout(cmd.Context(), hookBudget)
	defer cancel()
	if len(args) == 0 {
		return errors.New("no hook name")
	}
	h := collector.Hook{Name: args[0], Args: args[1:], Stdin: cmd.InOrStdin()}
	if !h.Recorded() {
		return nil
	}
	_, cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}
	c, err := newCapturer(cfg)
	if err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	evs, err := c.Capture(ctx, dir, h)
	if err != nil || len(evs) == 0 {
		return err
	}
	s := store.New(paths, c.Loc)
	if err := s.Append(ctx, evs...); err != nil {
		return err
	}
	return recordDiff(ctx, s, c, dir, evs)
}

// recordDiff appends the record of the changes of the commit evs record to
// the store, if any, capturing it within diffBudget.
func recordDiff(ctx context.Context, s *store.Store, c collector.Capturer, dir string, evs []event.Event) error {
	dctx, cancel := context.WithTimeout(ctx, diffBudget)
	defer cancel()
	r, err := c.Diff(dctx, dir, evs)
	if err != nil || r == nil {
		return err
	}
	return s.AppendDiffs(ctx, evs[0].FileTime(), *r)
}

// newCapturer returns the capturer for the scope, redaction and zone in cfg.
func newCapturer(cfg *config.Config) (collector.Capturer, error) {
	loc, err := cfg.Location()
	if err != nil {
		return collector.Capturer{}, err
	}
	env := platform.SystemEnv()
	c := collector.Capturer{
		Scope: collector.Scope{
			Identities: cfg.Identities,
			Roots:      cfg.Collect.Roots,
			Exclude:    cfg.Collect.Exclude,
			Aliases:    cfg.Collect.Aliases,
			Home:       env.Home,
			FoldCase:   env.FoldsCase(),
		},
		Loc:   loc,
		Diffs: cfg.Diffs,
	}
	c.Redact, err = configRedactor(cfg)
	return c, err
}

// logHookError appends err to the hook log under state, starting the log over
// once it passes hookLogLimit. Failing to log is ignored.
func logHookError(state string, args []string, err error) {
	if os.MkdirAll(state, 0o700) != nil {
		return
	}
	path := filepath.Join(state, hookLogName)
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if info, statErr := os.Stat(path); statErr == nil && info.Size() > hookLogLimit {
		flags = os.O_WRONLY | os.O_TRUNC
	}
	f, openErr := os.OpenFile(path, flags, 0o600)
	if openErr != nil {
		return
	}
	name := "hook"
	if len(args) > 0 {
		name = args[0]
	}
	_, _ = fmt.Fprintf(f, "%s %s: %v\n", time.Now().Format(time.RFC3339), name, err)
	_ = f.Close()
}
