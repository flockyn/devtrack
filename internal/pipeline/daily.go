package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/archive"
	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/internal/remote"
	"github.com/flockyn/devtrack/internal/store"
)

// Daily is one daily run. Its stages share it: each reads what the stages
// before it set.
type Daily struct {
	Day    time.Time
	Mode   string
	Store  *store.Store
	Lookup Lookup
	Push   func(ctx context.Context, through time.Time) error // syncs the log repo; nil skips it
	Notify func(ctx context.Context, p remote.Payload) error  // calls the remote webhook; nil skips it
	// PushStarts skips the webhook stage: the log repo's push starts the report.
	PushStarts bool
	// Archive archives a finished year once due; nil skips it.
	Archive func(ctx context.Context, now time.Time) (archive.Plan, error)
	// Archived reports whether year is archived, so its days are not
	// caught up; nil archives none.
	Archived func(year int) bool
	Log      io.Writer
	// State is the state dir that records when each day was reported; ""
	// records nothing. Now is the clock; nil is the system clock.
	State string
	Now   func() time.Time

	Reporter Reporter
	Outputs  []output.Output

	Events  []event.Event  // the day's events, set by collect
	Diffs   []diffs.Record // the day's commit changes, set by collect
	Found   Result         // the changes and notes, set by lookup
	Summary Summary        // the day's report, set by summarize
	Read    time.Time      // when the day's events were read, set by collect

	reported map[string]time.Time // when each day was reported, read by run
}

// stage is one named step of a daily run. The run goes on past a failed
// optional stage, and leaves out a stage whose skip says so, or whose why
// gives a reason, which it logs.
type stage struct {
	name     string
	run      func(d *Daily, ctx context.Context) error
	optional bool
	skip     func(d *Daily) bool
	why      func(d *Daily) string
}

var stages = []stage{
	{"collect", (*Daily).collect, false, nil, nil},
	{"lookup", (*Daily).lookup, true, nil, nil},
	{"push", (*Daily).push, false, func(d *Daily) bool { return d.Push == nil }, nil},
	{"summarize", (*Daily).summarize, true, (*Daily).remote, nil},
	{"webhook", (*Daily).notify, false, func(d *Daily) bool { return d.Notify == nil }, (*Daily).pushStarts},
	{"outputs", (*Daily).publish, false, func(d *Daily) bool { return d.remote() || len(d.Outputs) == 0 }, nil},
	{"archive", (*Daily).archive, true, func(d *Daily) bool { return d.Archive == nil }, nil},
}

// Run runs the stages in order, logging each with its duration, and stops
// after the push and the webhook call in remote mode. It returns an error wrapping ErrPartial when
// only optional stages failed, and sends any error to the alerting outputs.
func (d *Daily) Run(ctx context.Context) error {
	err := d.run(ctx)
	if err != nil {
		d.alert(ctx, fmt.Sprintf("devtrack daily %s: %v", d.Day.Format("2006-01-02"), err))
	}
	return err
}

// alert sends text to every output that alerts, logging the ones that fail.
func (d *Daily) alert(ctx context.Context, text string) {
	for _, o := range d.Outputs {
		if a, ok := o.(output.Alerter); ok {
			if err := a.Alert(ctx, text); err != nil {
				d.logf("alert", "failed: %v", err)
			}
		}
	}
}

// run catches up the late days, then runs the run's own day and the
// archive; see Run.
func (d *Daily) run(ctx context.Context) error {
	d.readReported()
	d.Lookup.gaveUp = map[string]bool{}
	late := d.catchUp(ctx)
	err := d.runDay(ctx)
	if err != nil && !errors.Is(err, ErrPartial) {
		return err
	}
	return errors.Join(late, err, d.runStages(ctx, stages[len(stages)-1:]))
}

// runDay runs the run day's stages, all but the archive, and records the day
// as reported when its events were read once its report went out, even past
// a failed optional stage.
func (d *Daily) runDay(ctx context.Context) error {
	err := d.runStages(ctx, stages[:len(stages)-1])
	if err != nil && !errors.Is(err, ErrPartial) || d.State == "" || !d.wentOut() {
		return err
	}
	date := d.Day.Format(time.DateOnly)
	if rerr := d.record(d.Read); rerr != nil {
		d.logf("record", "%s failed: %v", date, rerr)
		err = errors.Join(err, fmt.Errorf("%w: record %s: %w", ErrPartial, date, rerr))
	}
	return err
}

// wentOut reports whether the day's report went out once its required
// stages succeeded: a day with events in local mode needs its summary too.
func (d *Daily) wentOut() bool {
	return d.remote() || len(d.Events) == 0 || d.Summary.Path != ""
}

// readReported reads the reported days from the state dir, starting without
// them, logged, when their file can't be read.
func (d *Daily) readReported() {
	d.reported = map[string]time.Time{}
	if d.State == "" {
		return
	}
	got, err := ReadReported(d.State)
	if err != nil {
		d.logf("catch-up", "cannot read the reported days, starting without them: %v", err)
		return
	}
	d.reported = got
}

// catchUp rebuilds, oldest first, each of the last catchUpDays days whose
// events or diffs changed after its report, then sets the run back to its
// day. A day that fails is logged and left for the next run.
func (d *Daily) catchUp(ctx context.Context) error {
	own := d.Day
	defer d.at(own)
	late, err := d.lateDays(ctx)
	if err != nil {
		d.logf("catch-up", "failed: %v", err)
		return fmt.Errorf("%w: catch-up: %w", ErrPartial, err)
	}
	var partial error
	for _, day := range late {
		date := day.Format(time.DateOnly)
		d.logf("catch-up", "%s changed after its report; rebuilding it", date)
		d.at(day)
		if err := d.runDay(ctx); err != nil {
			d.logf("catch-up", "%s failed: %v", date, err)
			partial = errors.Join(partial, fmt.Errorf("%w: catch-up %s: %w", ErrPartial, date, err))
		}
	}
	return partial
}

// lateDays returns the days before the run's, at most catchUpDays back and
// outside the archived years, recorded as reported and changed since, oldest
// first. With the push trigger the push already names them, so it returns none.
func (d *Daily) lateDays(ctx context.Context) ([]time.Time, error) {
	if d.State == "" || d.PushStarts {
		return nil, nil
	}
	var late []time.Time
	for back := catchUpDays; back > 0; back-- {
		day := d.Day.AddDate(0, 0, -back)
		at, ok := d.reported[day.Format(time.DateOnly)]
		if !ok || d.Archived != nil && d.Archived(day.Year()) {
			continue
		}
		changed, err := d.Store.DayChanged(ctx, day)
		if err != nil {
			return nil, err
		}
		if changed.After(at.Add(-changeSlack)) {
			late = append(late, day)
		}
	}
	return late, nil
}

// at points the run at day, clearing what the stages set for another day.
func (d *Daily) at(day time.Time) {
	d.Day = day
	d.Events, d.Diffs, d.Found, d.Summary, d.Read = nil, nil, Result{}, Summary{}, time.Time{}
}

// runStages runs ss in order, going on past a failed optional stage.
func (d *Daily) runStages(ctx context.Context, ss []stage) error {
	var partial error
	for _, s := range ss {
		if s.skip != nil && s.skip(d) {
			continue
		}
		if s.why != nil {
			if why := s.why(d); why != "" {
				d.logf(s.name, "skipped, %s", why)
				continue
			}
		}
		start := time.Now()
		err := s.run(d, ctx)
		took := time.Since(start).Round(time.Millisecond)
		if err == nil {
			d.logf(s.name, "done in %s", took)
			continue
		}
		d.logf(s.name, "failed after %s: %v", took, err)
		if !s.optional {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		partial = errors.Join(partial, fmt.Errorf("%w: %s: %w", ErrPartial, s.name, err))
	}
	return partial
}

// now returns the time on the run's clock.
func (d *Daily) now() time.Time {
	if d.Now == nil {
		return time.Now()
	}
	return d.Now()
}

// remote reports whether the run is in remote mode, which ends at the webhook.
func (d *Daily) remote() bool {
	return d.Mode == config.ModeRemote
}

// pushStarts gives why the webhook stage is left out when the log repo's
// push starts the report, or "".
func (d *Daily) pushStarts() string {
	if d.PushStarts {
		return "the log repo's push starts the report"
	}
	return ""
}

// collect reads the day's events from the store, leaving out the checkouts
// older versions recorded.
func (d *Daily) collect(ctx context.Context) error {
	d.Read = d.now()
	evs, err := d.Store.Day(ctx, d.Day)
	if err != nil {
		return err
	}
	d.Events = slices.DeleteFunc(evs, func(e event.Event) bool { return e.Type == event.Checkout })
	d.logf("collect", "%d events", len(d.Events))
	d.Diffs, err = d.Store.Diffs(ctx, d.Day)
	return err
}

// lookup finds the changes of the day's branches on the code hosts.
func (d *Daily) lookup(ctx context.Context) error {
	for _, t := range d.Lookup.Hosts {
		if t.Unverified {
			d.logf("lookup", "warning: %s has ssl_verify = false; its certificate is not checked", t.Name)
		}
	}
	l := d.Lookup
	l.Logf = func(format string, args ...any) { d.logf("lookup", format, args...) }
	res, err := l.Run(ctx, d.Day, d.Events)
	if err != nil {
		res.Notes = append(res.Notes, "lookup failed: "+err.Error())
	}
	d.Found = res
	for _, c := range res.Changes {
		d.logf("lookup", "change #%d %s: %s %s", c.Number, c.State, c.Title, c.URL)
	}
	for _, n := range res.Notes {
		d.logf("lookup", "note: %s", n)
	}
	return err
}

// push syncs every unpushed day through the run's day to the log repo.
func (d *Daily) push(ctx context.Context) error {
	return d.Push(ctx, d.Day)
}

// notify calls the remote webhook with the day, its repos and how the lookup went.
func (d *Daily) notify(ctx context.Context) error {
	p := remote.Payload{
		Day:    d.Day.Format(time.DateOnly),
		Events: len(d.Events),
		Repos:  []remote.Repo{},
		Lookup: remote.LookupStatus{Changes: len(d.Found.Changes), Notes: append([]string{}, d.Found.Notes...)},
	}
	for _, e := range d.Events {
		if e.Repo == "" {
			continue
		}
		i := slices.IndexFunc(p.Repos, func(r remote.Repo) bool { return r.Name == e.Repo })
		if i < 0 {
			p.Repos = append(p.Repos, remote.Repo{Name: e.Repo, Branches: []string{}})
			i = len(p.Repos) - 1
		}
		p.Repos[i].Branches = appendNew(p.Repos[i].Branches, e.Branch)
	}
	return d.Notify(ctx, p)
}

// publish hands the day's report to every output, in order.
func (d *Daily) publish(ctx context.Context) error {
	r := output.Report{
		Day: d.Day, Path: d.Summary.Path, Content: d.Summary.Doc, Section: d.Summary.Section,
		Generated: d.Summary.Generated,
	}
	for _, o := range d.Outputs {
		if err := o.Publish(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

// archive archives a finished year once it is due.
func (d *Daily) archive(ctx context.Context) error {
	p, err := d.Archive(ctx, d.Day)
	if len(p.Files) > 0 {
		d.logf("archive", "%d files of %d in %s", len(p.Files), p.Year, p.Zip)
	}
	return err
}

// logf writes one line for the stage called name.
func (d *Daily) logf(name, format string, args ...any) {
	_, _ = fmt.Fprintf(d.Log, name+": "+format+"\n", args...)
}

// LockFileName is the file in the state dir that a daily run holds.
const LockFileName = "daily.lock"

// ErrRunning is returned by Lock while another daily run holds the lock.
var ErrRunning = errors.New("another daily run is in progress")

// Lock takes the daily run lock in the state dir, failing at once with
// ErrRunning while another run holds it.
func Lock(state string) (*platform.FileLock, error) {
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	l, err := platform.TryLock(filepath.Join(state, LockFileName))
	if errors.Is(err, platform.ErrLocked) {
		return nil, ErrRunning
	}
	return l, err
}

// ErrPartial marks a run where a stage failed but the run went on, such as a
// lookup that failed before the events were pushed.
var ErrPartial = errors.New("partly failed")

// lastRunFileName is the file in the state dir that records the last run.
const lastRunFileName = "daily.last"

// LastRun is when the last daily run started and how it ended: ok, partial
// or failed. It is zero before any run.
type LastRun struct {
	At      time.Time
	Outcome string
}

// RecordRun records a run that started at and ended with err in the state
// dir.
func RecordRun(state string, at time.Time, err error) error {
	outcome := "ok"
	switch {
	case errors.Is(err, ErrPartial):
		outcome = "partial"
	case err != nil:
		outcome = "failed"
	}
	if err := os.MkdirAll(state, 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	line := at.Format(time.RFC3339Nano) + " " + outcome + "\n"
	if err := os.WriteFile(filepath.Join(state, lastRunFileName), []byte(line), 0o600); err != nil {
		return fmt.Errorf("record the daily run: %w", err)
	}
	return nil
}

// reportedFileName is the file in the state dir that records when each day
// was reported.
const reportedFileName = "daily.reported"

// ReadReported returns when the report of each day recorded in the state
// dir was built, by its YYYY-MM-DD day.
func ReadReported(state string) (map[string]time.Time, error) {
	b, err := os.ReadFile(filepath.Join(state, reportedFileName))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]time.Time{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the reported days: %w", err)
	}
	got := map[string]time.Time{}
	if err := json.Unmarshal(b, &got); err != nil {
		return nil, fmt.Errorf("read the reported days: %w", err)
	}
	return got, nil
}

// catchUpDays is how many days before its own a run rebuilds.
const catchUpDays = 7

// changeSlack widens "changed after its report" to cover coarse file times;
// a day rebuilt without changes merges the same lines again.
const changeSlack = 2 * time.Second

// record records in the state dir that the run's day was reported at,
// forgetting the days too old for its catch-up.
func (d *Daily) record(at time.Time) error {
	oldest := d.Day.AddDate(0, 0, -catchUpDays).Format(time.DateOnly)
	for day := range d.reported {
		if day < oldest {
			delete(d.reported, day)
		}
	}
	d.reported[d.Day.Format(time.DateOnly)] = at
	b, err := json.Marshal(d.reported)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d.State, 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	return writeAtomic(filepath.Join(d.State, reportedFileName), b)
}

// writeAtomic writes b to path through a temporary file beside it, so path
// never holds a half-written copy.
func writeAtomic(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// ReadLastRun returns the run last recorded in the state dir.
func ReadLastRun(state string) (LastRun, error) {
	b, err := os.ReadFile(filepath.Join(state, lastRunFileName))
	if errors.Is(err, fs.ErrNotExist) {
		return LastRun{}, nil
	}
	if err != nil {
		return LastRun{}, fmt.Errorf("read the last daily run: %w", err)
	}
	at, outcome, _ := strings.Cut(strings.TrimSpace(string(b)), " ")
	last := LastRun{Outcome: outcome}
	if last.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
		return LastRun{}, fmt.Errorf("read the last daily run: %w", err)
	}
	return last, nil
}

// summarize merges the day into its report file.
func (d *Daily) summarize(ctx context.Context) error {
	if len(d.Events) == 0 {
		d.logf("summarize", "no events; no report")
		return nil
	}
	day := BuildDay(d.Day, d.Events, d.Found.Changes)
	day.Diffs = d.Diffs
	sum, err := d.Reporter.Merge(ctx, day)
	if err != nil {
		return err
	}
	if sum.Fallback && len(sum.Problems) > 0 {
		d.logf("summarize", "using the plain list: %v", sum.Problems)
	}
	d.Summary = sum
	return nil
}
