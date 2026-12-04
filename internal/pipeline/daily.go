package pipeline

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/flockyn/devtrack/internal/event"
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

// stage is one named step of a daily run.
type stage struct {
	name string
	run  func(d *Daily, ctx context.Context) error
}

var stages = []stage{
	{"collect", (*Daily).collect},
	{"lookup", (*Daily).lookup},
	{"push", (*Daily).push},
}

// Run runs the stages in order, logging each with its duration.
func (d *Daily) Run(ctx context.Context) error {
	for _, s := range stages {
		start := time.Now()
		err := s.run(d, ctx)
		took := time.Since(start).Round(time.Millisecond)
		if err != nil {
			d.logf(s.name, "failed after %s: %v", took, err)
			return fmt.Errorf("%s: %w", s.name, err)
		}
		d.logf(s.name, "done in %s", took)
	}
	return nil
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
