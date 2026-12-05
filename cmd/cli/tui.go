package cli

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/tui"
)

// stdoutIsTerminal reports whether the root command's output is a terminal.
var stdoutIsTerminal = isTerminal

// openTUI opens the terminal UI; tests replace it. It is set in init, as
// the TUI runs commands of the root that calls it.
var openTUI func(cmd *cobra.Command, version string) error

func init() { openTUI = runTUI }

// runTUI runs the terminal UI on today until the user quits it. Colors
// follow the terminal through the default renderer, and NO_COLOR turns them off.
func runTUI(cmd *cobra.Command, version string) error {
	deps, loc, err := tuiDeps(cmd, version)
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	m := tui.New(ctx, deps, time.Now().In(loc))
	_, err = tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx),
		tea.WithInput(cmd.InOrStdin()), tea.WithOutput(cmd.OutOrStdout())).Run()
	return err
}

// tuiDeps wires the TUI to the store, the shared entry parser and the
// pipeline, with the config that cmd's flags name, and returns its time zone.
func tuiDeps(cmd *cobra.Command, version string) (tui.Deps, *time.Location, error) {
	n, err := openNotes(cmd)
	if err != nil {
		return tui.Deps{}, nil, err
	}
	w := &tuiWiring{cmd: cmd, version: version, notes: n}
	return tui.Deps{
		Day:     n.store.Day,
		Add:     w.add,
		Preview: w.preview,
		Run: func(ctx context.Context, day time.Time) (string, error) {
			return w.command(ctx, "daily", "--date", day.Format(time.DateOnly))
		},
		Status: func(ctx context.Context, _ time.Time) (string, error) { return w.command(ctx, "status") },
	}, n.loc, nil
}

// tuiWiring is what the TUI's dependencies share.
type tuiWiring struct {
	cmd     *cobra.Command
	version string
	notes   *notes
}

// add parses line as "devtrack add" does and stores it on day.
func (w *tuiWiring) add(ctx context.Context, day time.Time, line string) error {
	e, err := collector.ParseEntry(line)
	if err != nil {
		return err
	}
	e.Text = w.notes.redact.Redact(e.Text)
	return w.notes.store.Append(ctx, e.Note(day.Truncate(time.Second)))
}

// preview returns the day's report section merged without the LLM and
// without looking up changes, so that it is quick and works offline.
func (w *tuiWiring) preview(ctx context.Context, day time.Time) (string, error) {
	_, cfg, err := loadConfig(w.cmd)
	if err != nil {
		return "", err
	}
	plain := *cfg
	plain.LLM = nil
	m, err := pipeline.NewMerger(&plain)
	if err != nil {
		return "", err
	}
	dir, err := logrepo.Dir(cfg.LogRepo)
	if err != nil {
		return "", err
	}
	name, err := report.RenderFilename(cfg.Report.Filename, day)
	if err != nil {
		return "", err
	}
	doc, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	evs, err := w.notes.store.Day(ctx, day)
	if err != nil {
		return "", err
	}
	merged, err := m.Merge(ctx, report.Current{Doc: doc}, pipeline.BuildDay(day, evs, nil))
	return string(merged.Section), err
}

// command runs the devtrack command args, with the --config given, and
// returns what it printed.
func (w *tuiWiring) command(ctx context.Context, args ...string) (string, error) {
	if path, _ := w.cmd.Flags().GetString(configFlag); path != "" {
		args = append(args, "--"+configFlag, path)
	}
	root := NewRootCmd(w.version)
	var out bytes.Buffer
	root.SetIn(&bytes.Buffer{})
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	return out.String(), err
}
