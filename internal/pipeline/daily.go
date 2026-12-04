package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

// Daily is one daily run. Its stages share it: each reads what the stages
// before it set.
type Daily struct {
	Day    time.Time
	Mode   string
	Store  *store.Store
	Lookup Lookup
	Push   func(ctx context.Context, through time.Time) error // syncs the log repo
	Log    io.Writer

	Events []event.Event // the day's events, set by collect
	Found  Result        // the changes and notes, set by lookup
}

// stage is one named step of a daily run. The run goes on past a failed
// optional stage.
type stage struct {
	name     string
	run      func(d *Daily, ctx context.Context) error
	optional bool
}

var stages = []stage{
	{"collect", (*Daily).collect, false},
	{"lookup", (*Daily).lookup, true},
	{"push", (*Daily).push, false},
}

// Run runs the stages in order, logging each with its duration, and stops
// after the push in remote mode. It returns an error wrapping ErrPartial when
// only optional stages failed.
func (d *Daily) Run(ctx context.Context) error {
	var partial error
	for _, s := range stages {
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
		partial = fmt.Errorf("%w: %s: %w", ErrPartial, s.name, err)
	}
	if d.Mode == config.ModeRemote {
		d.logf("remote", "calling the webhook is not supported yet; stopping after the push")
	}
	return partial
}

// collect reads the day's events from the store.
func (d *Daily) collect(ctx context.Context) error {
	evs, err := d.Store.Day(ctx, d.Day)
	if err != nil {
		return err
	}
	d.Events = evs
	d.logf("collect", "%d events", len(evs))
	return nil
}

// lookup finds the changes of the day's branches on the code hosts.
func (d *Daily) lookup(ctx context.Context) error {
	res, err := d.Lookup.Run(ctx, d.Day, d.Events)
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
