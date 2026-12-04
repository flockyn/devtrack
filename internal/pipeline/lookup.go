package pipeline

import (
	"context"
	"slices"
	"time"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/plugin/host"
)

// retryEvery is how often an unreachable host is checked again.
const retryEvery = time.Minute

// Target is a configured code host.
type Target struct {
	Name string // shown in notes
	URL  string // checked for reachability when VPN is set
	VPN  bool   // reachable only through a VPN
	Host host.Host
}

// Lookup looks up the day's merge and pull requests on the code hosts.
type Lookup struct {
	Hosts    []Target
	Deadline time.Time // when to stop waiting for an unreachable host

	Reach func(ctx context.Context, rawURL string) error
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
}

// Result holds the changes found and notes on hosts that were skipped.
type Result struct {
	Changes []host.Change
	Notes   []string
}

// Run returns the changes of the branches in evs on every host.
func (l Lookup) Run(ctx context.Context, day time.Time, evs []event.Event) (Result, error) {
	var res Result
	branches := pushedBranches(evs)
	for _, t := range l.Hosts {
		if t.VPN {
			if err := l.wait(ctx, t); err != nil {
				return res, err
			}
		}
		changes, err := t.Host.Changes(ctx, day, branches)
		if err != nil {
			return res, err
		}
		res.Changes = append(res.Changes, changes...)
	}
	return res, nil
}

// wait returns once t is reachable.
func (l Lookup) wait(ctx context.Context, t Target) error {
	for l.Reach(ctx, t.URL) != nil {
		if err := l.Sleep(ctx, retryEvery); err != nil {
			return err
		}
	}
	return nil
}

// pushedBranches returns the distinct branches in evs that have a remote, in order.
func pushedBranches(evs []event.Event) []host.Branch {
	var out []host.Branch
	for _, e := range evs {
		b := host.Branch{Remote: e.Remote, Name: e.Branch}
		if b.Remote != "" && b.Name != "" && !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	return out
}
