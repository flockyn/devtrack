package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/flockyn/devtrack/internal/archive"
	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

const addTemplate = `# One entry per line; empty lines and lines starting with # are ignored.
# Start a line with @ for a meeting, ! for a blocker or > for a next step;
# anything else is work. End it with HH:MM-HH:MM for a time range and
# #project for a project, such as:
#
#   @ Sprint planning 10:00-11:00 #shop
`

type addOptions struct {
	editor    bool
	kind      string
	timeRange string
	project   string
	date      string
}

func newAddCmd() *cobra.Command {
	o := &addOptions{}
	cmd := &cobra.Command{
		Use:   `add ["<text>"]`,
		Short: "Add a manual entry: work, a meeting, a blocker or a next step",
		Long: `Add a manual entry for work Git can't see.

With text, adds one entry. Without, reads one entry per line from stdin when
it is piped, else opens the entry form in the terminal. --editor opens
$VISUAL or $EDITOR on a short template instead.

A line may start with @ (meeting), ! (blocker) or > (next step), and end with
HH:MM-HH:MM (time range) and #project. The flags apply to every entry and win
over what the text says.`,
		Example: `  devtrack add "Support QA with the release"
  devtrack add "@ Sprint planning 10:00-11:00 #shop"
  devtrack add "Waiting for VPN access" --kind blocker --date 2026-12-01
  devtrack add --editor`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAdd(cmd, args, o)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&o.editor, "editor", false, "write the entries in $EDITOR")
	f.StringVar(&o.kind, "kind", "", "work, meeting, blocker or next (default: from the text, else work)")
	f.StringVar(&o.timeRange, "time", "", "time range, such as 09:00-18:00")
	f.StringVar(&o.project, "project", "", "repo or alias the entry belongs to")
	f.StringVar(&o.date, "date", "", "day of the entry, YYYY-MM-DD (default: today)")
	return cmd
}

func runAdd(cmd *cobra.Command, args []string, o *addOptions) error {
	if o.editor && len(args) > 0 {
		return errors.New("give the text or --editor, not both")
	}
	if err := o.check(); err != nil {
		return err
	}
	n, err := openNotes(cmd)
	if err != nil {
		return err
	}
	at, err := dayTime(o.date, n.loc)
	if err != nil {
		return err
	}
	if len(args) == 0 && !o.editor && stdinIsTerminal(cmd.InOrStdin()) {
		e := o.apply(collector.Entry{})
		return openAddForm(cmd, n, event.Event{Time: at, Kind: e.Kind, TimeFrom: e.TimeFrom, TimeTo: e.TimeTo, Project: e.Project})
	}
	entries, err := readEntries(cmd, args, o.editor)
	if err != nil {
		return err
	}
	evs := make([]event.Event, len(entries))
	for i, e := range entries {
		e = o.apply(e)
		e.Text = n.redact.Redact(e.Text)
		evs[i] = e.Note(at)
	}
	if err := n.append(cmd.Context(), evs...); err != nil {
		return err
	}
	return printAdded(cmd.OutOrStdout(), n.loc, evs)
}

// printAdded prints a line with the short id, time, kind and entry of each
// added note.
func printAdded(w io.Writer, loc *time.Location, evs []event.Event) error {
	for _, e := range evs {
		if _, err := fmt.Fprintf(w, "Added %s  %s  %s  %s\n", shortID(e.ID), e.When(loc), e.Label(), e.Describe()); err != nil {
			return err
		}
	}
	return nil
}

// check validates the --kind and --time flags.
func (o *addOptions) check() error {
	if o.kind != "" {
		if _, err := collector.ParseKind(o.kind); err != nil {
			return fmt.Errorf("--kind: %w", err)
		}
	}
	if o.timeRange != "" {
		if _, _, err := collector.ParseTimeRange(o.timeRange); err != nil {
			return fmt.Errorf("--time: %w", err)
		}
	}
	return nil
}

// apply returns e with the values of the flags that were given.
func (o *addOptions) apply(e collector.Entry) collector.Entry {
	if o.kind != "" {
		e.Kind = o.kind
	}
	if o.timeRange != "" {
		e.TimeFrom, e.TimeTo, _ = collector.ParseTimeRange(o.timeRange)
	}
	if o.project != "" {
		e.Project = o.project
	}
	return e
}

// readEntries parses the entries from args, the editor or stdin.
func readEntries(cmd *cobra.Command, args []string, editor bool) ([]collector.Entry, error) {
	if len(args) > 0 {
		e, err := collector.ParseEntry(strings.Join(args, " "))
		if err != nil {
			return nil, err
		}
		return []collector.Entry{e}, nil
	}
	var text []byte
	var err error
	if editor {
		text, err = editEntries(cmd)
	} else {
		text, err = io.ReadAll(cmd.InOrStdin())
	}
	if err != nil {
		return nil, err
	}
	return parseLines(text)
}

// editEntries opens the entry template in the editor and returns the result.
func editEntries(cmd *cobra.Command) (_ []byte, err error) {
	f, err := os.CreateTemp("", "devtrack-add-*.txt")
	if err != nil {
		return nil, fmt.Errorf("create entry file: %w", err)
	}
	path := f.Name()
	defer func() { err = errors.Join(err, os.Remove(path)) }()
	_, err = f.WriteString(addTemplate)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, fmt.Errorf("write entry file: %w", err)
	}
	if err := runEditor(cmd, path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// parseLines parses each line of text that is not empty or a # comment,
// naming the line of every error. It fails when there is no entry.
func parseLines(text []byte) ([]collector.Entry, error) {
	text = bytes.TrimPrefix(text, []byte("\xef\xbb\xbf"))
	var entries []collector.Entry
	var errs []error
	sc := bufio.NewScanner(bytes.NewReader(text))
	for no := 1; sc.Scan(); no++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		e, err := collector.ParseEntry(line)
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: %w", no, err))
			continue
		}
		entries = append(entries, e)
	}
	if err := errors.Join(append(errs, sc.Err())...); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, errors.New("no entries to add")
	}
	return entries, nil
}

// stdinIsTerminal reports whether "devtrack add" reads from a terminal;
// tests replace it.
var stdinIsTerminal = isTerminal

// openAddForm opens the TUI form for one entry on the day of e.Time, filled
// from e; tests replace it. It is set in init, as the wiring builds the root.
var openAddForm func(cmd *cobra.Command, n *notes, e event.Event) error

// isTerminal reports whether stream, a reader or a writer, is an
// interactive terminal.
func isTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// notes is what the manual entry commands share: the store, its time zone,
// the redactor for note text, the schedule, the repo aliases and the archive.
type notes struct {
	store    *store.Store
	loc      *time.Location
	redact   *collector.Redactor
	schedule config.Schedule
	aliases  map[string]string
	archive  *archive.Archiver // nil without a log repo
}

// append stores evs, refusing them all when one is for a day of a year the
// log repo has archived.
func (n *notes) append(ctx context.Context, evs ...event.Event) error {
	if n.archive == nil {
		return n.store.Append(ctx, evs...)
	}
	for _, e := range evs {
		year := e.FileTime().In(n.loc).Year()
		if zip, ok := n.archive.Zip(year); ok {
			return fmt.Errorf("%d is archived in %s; notes for it can no longer change", year, zip)
		}
	}
	return n.store.Append(ctx, evs...)
}

// openNotes opens the store with the config's time zone and redaction, or
// the defaults when there is no config file.
func openNotes(cmd *cobra.Command) (*notes, error) {
	cfg := config.Default()
	path, found, err := configPath(cmd)
	if err != nil {
		return nil, err
	}
	if found {
		loaded, err := config.Load(path)
		if err != nil {
			return nil, err
		}
		cfg = *loaded
	} else if cmd.Flags().Changed(configFlag) {
		return nil, fmt.Errorf("no config file at %s", path)
	}
	loc, err := cfg.Location()
	if err != nil {
		return nil, err
	}
	n := &notes{loc: loc, schedule: cfg.Schedule, aliases: cfg.Collect.Aliases}
	if n.redact, err = configRedactor(&cfg); err != nil {
		return nil, err
	}
	paths, err := platform.DefaultPaths()
	if err != nil {
		return nil, err
	}
	n.store = store.New(paths, loc)
	if cfg.LogRepo.Path != "" {
		repo := logrepo.New(cfg.LogRepo, n.store, paths.State)
		if n.archive, err = pipeline.NewArchiver(&cfg, repo, n.store); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// configRedactor returns the redactor cfg enables, or nil.
func configRedactor(cfg *config.Config) (*collector.Redactor, error) {
	if r := cfg.Collect.Redaction; r.Enabled {
		return collector.NewRedactor(r.Patterns)
	}
	return nil, nil
}

// dayTime returns the current time in loc, moved to date (YYYY-MM-DD) when
// one is given.
func dayTime(date string, loc *time.Location) (time.Time, error) {
	now := time.Now().In(loc).Truncate(time.Second)
	if date == "" {
		return now, nil
	}
	return collector.ParseDay(date, now)
}
