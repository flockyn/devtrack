package cli

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/tui"
)

// stdoutIsTerminal reports whether the root command's output is a terminal.
var stdoutIsTerminal = isTerminal

// openTUI opens the terminal UI; tests replace it. It is set in init, as
// the TUI runs commands of the root that calls it.
var openTUI func(cmd *cobra.Command, version string) error

func init() { openTUI, openAddForm = runTUI, runAddForm }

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

// runAddForm runs the TUI form for one entry on day, filled from e, and
// prints the entry it adds.
func runAddForm(cmd *cobra.Command, day time.Time, e event.Event) error {
	n, err := openNotes(cmd)
	if err != nil {
		return err
	}
	w := &tuiWiring{cmd: cmd, notes: n}
	deps := tui.Deps{Save: w.save, Projects: w.projects}
	ctx := cmd.Context()
	_, err = tea.NewProgram(tui.NewForm(ctx, deps, day, e), tea.WithContext(ctx),
		tea.WithInput(cmd.InOrStdin()), tea.WithOutput(cmd.OutOrStdout())).Run()
	for _, a := range w.added {
		if _, perr := fmt.Fprintf(cmd.OutOrStdout(), "Added %s  %s  %s  %s\n", shortID(a.ID), a.When(n.loc), a.Label(), a.Describe()); perr != nil {
			return perr
		}
	}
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
		Status:   func(ctx context.Context, _ time.Time) (string, error) { return w.command(ctx, "status") },
		Save:     w.save,
		Edit:     w.edit,
		Remove:   w.remove,
		Projects: w.projects,
	}, n.loc, nil
}

// tuiWiring is what the TUI's dependencies share.
type tuiWiring struct {
	cmd     *cobra.Command
	version string
	notes   *notes
	added   []event.Event // the notes save stored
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

// save stores the form's entry e on day.
func (w *tuiWiring) save(ctx context.Context, day time.Time, e collector.Entry) error {
	e.Text = w.notes.redact.Redact(e.Text)
	note := e.Note(day.Truncate(time.Second))
	if err := w.notes.store.Append(ctx, note); err != nil {
		return err
	}
	w.added = append(w.added, note)
	return nil
}

// edit appends a note_updated event that gives target the fields of e.
func (w *tuiWiring) edit(ctx context.Context, target event.Event, e collector.Entry) error {
	e.Text = w.notes.redact.Redact(e.Text)
	now := time.Now().In(w.notes.loc)
	return w.notes.store.Append(ctx, event.Update(target, e.Note(target.Time), now))
}

// remove appends a note_removed event for target.
func (w *tuiWiring) remove(ctx context.Context, target event.Event) error {
	return w.notes.store.Append(ctx, event.Remove(target, time.Now().In(w.notes.loc)))
}

// recentDays is how many days, through the shown one, the form takes its
// project suggestions from.
const recentDays = 14

// projects returns the aliases and the repos and projects of the recent
// days through day, sorted and without repeats.
func (w *tuiWiring) projects(ctx context.Context, day time.Time) ([]string, error) {
	var names []string
	for _, alias := range w.notes.aliases {
		names = append(names, alias)
	}
	days, err := w.notes.store.Days(ctx, day.AddDate(0, 0, 1-recentDays), day)
	if err != nil {
		return nil, err
	}
	for _, d := range days {
		evs, err := w.notes.store.Day(ctx, d)
		if err != nil {
			return nil, err
		}
		for _, e := range evs {
			names = append(names, e.Repo, e.Project)
		}
	}
	slices.Sort(names)
	return slices.DeleteFunc(slices.Compact(names), func(s string) bool { return s == "" }), nil
}

// preview returns the day's report section as "report preview" merges it,
// but without the LLM and the change lookup, so it is quick and works offline.
func (w *tuiWiring) preview(ctx context.Context, day time.Time) (string, error) {
	_, cfg, err := loadConfig(w.cmd)
	if err != nil {
		return "", err
	}
	plain := *cfg
	plain.LLM = nil
	d := &pipeline.Daily{Day: day, Store: w.notes.store, Lookup: pipeline.Lookup{Skip: true}}
	if err := runPreview(ctx, &plain, d); err != nil {
		return "", err
	}
	return string(d.Summary.Section), nil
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
