package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/tui"
)

// stdoutIsTerminal reports whether the root command's output is a terminal.
var stdoutIsTerminal = isTerminal

// openTUI opens the terminal UI; tests replace it. It is set in init, as
// the TUI runs commands of the root that calls it.
var openTUI func(cmd *cobra.Command, version string) error

func init() { openTUI, openAddForm, openSettings = runTUI, runAddForm, runSettings }

// clock is the TUI's time when it opens and when it saves a note; tests
// replace it.
var clock = time.Now

// runTUI runs the terminal UI on today until the user quits it. Colors
// follow the terminal through the default renderer, and NO_COLOR turns them off.
func runTUI(cmd *cobra.Command, version string) error {
	deps, opened, err := tuiDeps(cmd, version)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(cmd.Context())
	var calls inFlight
	m := tui.New(ctx, calls.wrap(deps), opened)
	_, err = tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx),
		tea.WithInput(cmd.InOrStdin()), tea.WithOutput(cmd.OutOrStdout())).Run()
	cancel()
	calls.wait()
	return err
}

// runAddForm runs the TUI form for one entry on the day of e.Time, filled
// from e, and prints the entry it adds.
func runAddForm(cmd *cobra.Command, n *notes, e event.Event) error {
	w := &tuiWiring{cmd: cmd, notes: n, opened: clock().In(n.loc)}
	ctx, cancel := context.WithCancel(cmd.Context())
	var calls inFlight
	deps := calls.wrap(tui.Deps{Save: w.save, Projects: w.projects})
	_, err := tea.NewProgram(tui.New(ctx, deps, e.Time).OnlyForm(e), tea.WithContext(ctx),
		tea.WithInput(cmd.InOrStdin()), tea.WithOutput(cmd.OutOrStdout())).Run()
	cancel()
	calls.wait()
	return errors.Join(err, printAdded(cmd.OutOrStdout(), n.loc, w.added))
}

// inFlight tracks the calls a Bubble Tea program runs in the background,
// which it does not wait for when it quits.
type inFlight struct {
	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

// do runs fn, or returns context.Canceled once wait has begun.
func (f *inFlight) do(fn func() error) error {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return context.Canceled
	}
	f.wg.Add(1)
	f.mu.Unlock()
	defer f.wg.Done()
	return fn()
}

// wait stops new calls and waits for the running ones to return.
func (f *inFlight) wait() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	f.wg.Wait()
}

// wrap returns d with each call run through f.do.
func (f *inFlight) wrap(d tui.Deps) tui.Deps {
	day, add, preview, run, status := d.Day, d.Add, d.Preview, d.Run, d.Status
	remove, save, edit, projects, count := d.Remove, d.Save, d.Edit, d.Projects, d.Count
	reported, readConfig, saveConfig, install, reload := d.Reported, d.Config, d.SaveConfig, d.Install, d.Reload
	text := func(fn func(context.Context, time.Time) (string, error)) func(context.Context, time.Time) (string, error) {
		return func(ctx context.Context, t time.Time) (string, error) {
			return tracked(f, func() (string, error) { return fn(ctx, t) })
		}
	}
	out := tui.Deps{
		Day: func(ctx context.Context, t time.Time) ([]event.Event, error) {
			return tracked(f, func() ([]event.Event, error) { return day(ctx, t) })
		},
		Add: func(ctx context.Context, t time.Time, line string) error {
			return f.do(func() error { return add(ctx, t, line) })
		},
		Preview: text(preview),
		Run:     text(run),
		Status:  text(status),
		Remove: func(ctx context.Context, target event.Event) error {
			return f.do(func() error { return remove(ctx, target) })
		},
		Save: func(ctx context.Context, t time.Time, e collector.Entry) error {
			return f.do(func() error { return save(ctx, t, e) })
		},
		Edit: func(ctx context.Context, target event.Event, e collector.Entry) error {
			return f.do(func() error { return edit(ctx, target, e) })
		},
		Projects: func(ctx context.Context, t time.Time) ([]string, error) {
			return tracked(f, func() ([]string, error) { return projects(ctx, t) })
		},
		Count: func(ctx context.Context, t time.Time) (int, error) {
			return tracked(f, func() (int, error) { return count(ctx, t) })
		},
		Reported: func(ctx context.Context) (map[string]time.Time, error) {
			return tracked(f, func() (map[string]time.Time, error) { return reported(ctx) })
		},
		Config: func() (string, []byte, error) {
			var path string
			data, err := tracked(f, func() (data []byte, err error) {
				path, data, err = readConfig()
				return data, err
			})
			return path, data, err
		},
		SaveConfig: func(was, data []byte, force bool) error {
			return f.do(func() error { return saveConfig(was, data, force) })
		},
		Install: func(ctx context.Context) (string, error) {
			return tracked(f, func() (string, error) { return install(ctx) })
		},
		LookupEnv: d.LookupEnv,
	}
	if reload != nil { // Settings alone has nothing to reload
		out.Reload = func() error { return f.do(reload) }
	}
	return out
}

// tracked is f.do for a call that returns a value.
func tracked[T any](f *inFlight, fn func() (T, error)) (T, error) {
	var v T
	err := f.do(func() (err error) {
		v, err = fn()
		return err
	})
	return v, err
}

// tuiDeps wires the TUI to the store, the shared entry parser and the
// pipeline, with the config that cmd's flags name, and returns the time it
// opens on.
func tuiDeps(cmd *cobra.Command, version string) (tui.Deps, time.Time, error) {
	n, err := openNotes(cmd)
	if err != nil {
		return tui.Deps{}, time.Time{}, err
	}
	w := &tuiWiring{cmd: cmd, version: version, notes: n, opened: clock().In(n.loc)}
	deps := tui.Deps{
		Day: func(ctx context.Context, day time.Time) ([]event.Event, error) {
			return w.current().store.Day(ctx, day)
		},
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
		Count: func(ctx context.Context, day time.Time) (int, error) {
			evs, err := w.current().store.Day(ctx, day)
			return len(evs), err
		},
		Reported: func(context.Context) (map[string]time.Time, error) {
			paths, err := platform.DefaultPaths()
			if err != nil {
				return nil, err
			}
			return pipeline.ReadReported(paths.State)
		},
	}
	wireSettings(&deps, cmd, version)
	deps.Reload = w.reload
	return deps, w.opened, nil
}

// tuiWiring is what the TUI's dependencies share.
type tuiWiring struct {
	cmd     *cobra.Command
	version string
	mu      sync.RWMutex
	notes   *notes        // read through current, as reload replaces it
	opened  time.Time     // the clock's time when the view opened
	added   []event.Event // the notes save stored
}

// current is the notes of the config as last read.
func (w *tuiWiring) current() *notes {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.notes
}

// reload reads the config again, so its time zone, aliases, redaction,
// schedule and archive apply to the calls after it.
func (w *tuiWiring) reload() error {
	n, err := openNotes(w.cmd)
	if err != nil {
		return err
	}
	w.mu.Lock()
	w.notes = n
	w.mu.Unlock()
	return nil
}

// add parses line as "devtrack add" does and stores it on day.
func (w *tuiWiring) add(ctx context.Context, day time.Time, line string) error {
	e, err := collector.ParseEntry(line)
	if err != nil {
		return err
	}
	return w.save(ctx, day, e)
}

// save stores the form's entry e at the clock's time in the configured zone,
// or on day at that time of day when day is not the one the view opened on.
func (w *tuiWiring) save(ctx context.Context, day time.Time, e collector.Entry) error {
	n := w.current()
	e.Text = n.redact.Redact(e.Text)
	at := clock().In(n.loc).Truncate(time.Second)
	if day = day.In(n.loc); day.Format(time.DateOnly) != w.opened.Format(time.DateOnly) {
		at = time.Date(day.Year(), day.Month(), day.Day(), at.Hour(), at.Minute(), at.Second(), 0, n.loc)
	}
	note := e.Note(at)
	if err := n.append(ctx, note); err != nil {
		return err
	}
	w.added = append(w.added, note)
	return nil
}

// edit appends a note_updated event that gives target the fields of e.
func (w *tuiWiring) edit(ctx context.Context, target event.Event, e collector.Entry) error {
	n := w.current()
	e.Text = n.redact.Redact(e.Text)
	return n.append(ctx, event.Update(target, e.Note(target.Time), time.Now().In(n.loc)))
}

// remove appends a note_removed event for target.
func (w *tuiWiring) remove(ctx context.Context, target event.Event) error {
	n := w.current()
	return n.append(ctx, event.Remove(target, time.Now().In(n.loc)))
}

// recentDays is how many days, through the shown one, the form takes its
// project suggestions from.
const recentDays = 14

// projects returns the aliases and the repos and projects of the recent
// days through day, sorted and without repeats.
func (w *tuiWiring) projects(ctx context.Context, day time.Time) ([]string, error) {
	var names []string
	n := w.current()
	for _, alias := range n.aliases {
		names = append(names, alias)
	}
	for i := range recentDays {
		evs, err := n.store.Day(ctx, day.AddDate(0, 0, -i))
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
	d := &pipeline.Daily{Day: day, Store: w.current().store, Lookup: pipeline.Lookup{Skip: true}}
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

// openSettings opens Settings alone; tests replace it. It is set in init, as
// Settings runs commands of the root that calls it.
var openSettings func(cmd *cobra.Command) error

// runSettings runs the terminal UI on Settings alone until the user leaves it.
func runSettings(cmd *cobra.Command) error {
	var d tui.Deps
	wireSettings(&d, cmd, cmd.Root().Version)
	if _, _, err := d.Config(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(cmd.Context())
	var calls inFlight
	m := tui.New(ctx, calls.wrap(d), clock()).OnlySettings()
	final, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx),
		tea.WithInput(cmd.InOrStdin()), tea.WithOutput(cmd.OutOrStdout())).Run()
	cancel()
	calls.wait()
	if err != nil {
		return err
	}
	if fm, ok := final.(tui.Model); ok {
		return fm.Err()
	}
	return nil
}

// wireSettings wires Settings to the config file cmd's flags name: read
// once it is private, saved in place, and devtrack install run with it.
func wireSettings(d *tui.Deps, cmd *cobra.Command, version string) {
	w := &tuiWiring{cmd: cmd, version: version}
	d.Config = func() (string, []byte, error) {
		path, err := existingConfig(cmd)
		if err != nil {
			return "", nil, err
		}
		if err := platform.CheckPrivateFile(path); err != nil {
			return "", nil, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", nil, fmt.Errorf("read config: %w", err)
		}
		return shownPath(path), data, nil
	}
	d.SaveConfig = func(was, data []byte, force bool) error {
		path, err := existingConfig(cmd)
		if err != nil {
			return err
		}
		if force {
			return config.Overwrite(path, data)
		}
		return config.Save(path, was, data)
	}
	d.Install = func(ctx context.Context) (string, error) { return w.command(ctx, "install") }
	d.LookupEnv = os.LookupEnv
}

// existingConfig returns the path of the config file, pointing to init
// when it is missing.
func existingConfig(cmd *cobra.Command) (string, error) {
	path, found, err := configPath(cmd)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("no config file at %s; run \"devtrack init\" to create one", path)
	}
	return path, nil
}

// shownPath is path with the home folder written as ~.
func shownPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~/" + filepath.ToSlash(rest)
	}
	return path
}
