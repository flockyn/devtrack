package pipeline

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"slices"
	"time"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/internal/plugin/output"
)

// retryEvery is how often an unreachable host is checked again; dialTimeout
// bounds each check.
const (
	retryEvery  = time.Minute
	dialTimeout = 5 * time.Second
)

// Target is a configured code host.
type Target struct {
	Name       string // shown in notes
	URL        string // checked for reachability when VPN is set
	VPN        bool   // reachable only through a VPN
	Unverified bool   // its certificate is not checked
	Mine       bool   // also look up the user's own requests
	Host       host.Host
}

// Lookup looks up the day's merge and pull requests on the code hosts.
type Lookup struct {
	Hosts    []Target
	Skip     bool         // look up nothing
	Deadline time.Time    // when to stop waiting for an unreachable host; zero waits not at all
	Asker    output.Asker // asks whether to keep waiting; nil waits unasked

	// Aliases are the configured repo display names, by repo path; a
	// request of a repo with one is named after it, not the host's project.
	Aliases map[string]string

	// Logf writes a line to the run log; nil logs nothing.
	Logf func(format string, args ...any)

	// Reach, Now and Sleep stand in for the network and the clock; nil uses
	// a TCP dial and the system clock.
	Reach func(ctx context.Context, rawURL string) error
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error

	// gaveUp holds the VPN hosts skipped earlier in the run, by name, so its
	// other days skip them at once; nil remembers none.
	gaveUp map[string]bool
}

// Result holds the changes found and notes on hosts that were skipped.
type Result struct {
	Changes []host.Change
	Notes   []string
	Looked  []host.Branch // the branches whose host answered
}

// Run returns the changes of the branches in evs, each from the host that owns it.
func (l Lookup) Run(ctx context.Context, day time.Time, evs []event.Event) (Result, error) {
	var res Result
	if l.Skip {
		res.Notes = append(res.Notes, "lookup skipped on request")
		return res, nil
	}
	l.setDefaults()
	branches := pushedBranches(evs)
	for _, t := range l.Hosts {
		own := ownBranches(t.Host, branches)
		if len(own) == 0 && !t.Mine {
			continue
		}
		if t.VPN && l.gaveUp[t.Name] {
			res.Notes = append(res.Notes, t.Name+": lookup skipped earlier in this run")
			continue
		}
		if t.VPN {
			note, err := l.wait(ctx, t)
			if err != nil {
				return res, err
			}
			if note != "" {
				res.Notes = append(res.Notes, note)
				if l.gaveUp != nil {
					l.gaveUp[t.Name] = true
				}
				continue
			}
		}
		found, err := t.lookUp(ctx, day, own)
		if err != nil {
			return res, err
		}
		res.Changes = append(res.Changes, found.Changes...)
		res.Looked = append(res.Looked, found.Looked...)
	}
	l.nameByAlias(res.Changes, evs)
	return res, nil
}

// lookUp returns the changes of the branches own on t and, when t has Mine
// set, the user's own requests not found that way, with the branches looked up.
func (t Target) lookUp(ctx context.Context, day time.Time, own []host.Branch) (Result, error) {
	var res Result
	if len(own) > 0 {
		changes, err := t.Host.Changes(ctx, day, own)
		if err != nil {
			return res, err
		}
		res.Changes, res.Looked = changes, own
	}
	if !t.Mine {
		return res, nil
	}
	mine, err := t.Host.Mine(ctx, day)
	if err != nil {
		return res, err
	}
	for _, c := range mine {
		res.Looked = appendNew(res.Looked, c.Branch)
		if !slices.ContainsFunc(res.Changes, func(f host.Change) bool { return f.URL == c.URL }) {
			res.Changes = append(res.Changes, c)
		}
	}
	return res, nil
}

// nameByAlias names each change of a repo with an alias after that alias.
func (l Lookup) nameByAlias(changes []host.Change, evs []event.Event) {
	aliases := map[string]bool{}
	for _, a := range l.Aliases {
		aliases[a] = true
	}
	repos := repoOfRemote(evs)
	for i, c := range changes {
		if r := repos[c.Branch.Remote]; aliases[r] {
			changes[i].Project = r
		}
	}
}

// setDefaults fills in the network and clock funcs left nil.
func (l *Lookup) setDefaults() {
	if l.Reach == nil {
		l.Reach = dial
	}
	if l.Now == nil {
		l.Now = time.Now
	}
	if l.Sleep == nil {
		l.Sleep = sleep
	}
	if l.Logf == nil {
		l.Logf = func(string, ...any) {}
	}
}

// dial opens and closes a TCP connection to the host and port of rawURL.
func dial(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return err
	}
	return conn.Close()
}

// sleep waits for d, or until ctx is done.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// wait returns once t is reachable, or with a note saying why it was skipped.
// With an Asker it checks t while the question is open; whichever comes first wins.
func (l Lookup) wait(ctx context.Context, t Target) (string, error) {
	err := l.Reach(ctx, t.URL)
	if err == nil {
		return "", nil
	}
	waiting := l.Now().Before(l.Deadline)
	if waiting {
		l.Logf("waiting for %s (VPN) until %s; connect the VPN or press Ctrl+C", t.Name, l.Deadline.Format("15:04"))
	}
	sleepCtx, answers := ctx, (<-chan bool)(nil)
	if l.Asker != nil && waiting {
		var stop func()
		sleepCtx, answers, stop = l.ask(ctx, t)
		defer stop()
	}
	for {
		left := l.Deadline.Sub(l.Now())
		if left <= 0 && l.Deadline.IsZero() {
			return fmt.Sprintf("%s: lookup skipped, not reachable: %v", t.Name, err), nil
		}
		if left <= 0 {
			return fmt.Sprintf("%s: lookup skipped, not reachable by the wait deadline %s: %v",
				t.Name, l.Deadline.Format("15:04"), err), nil
		}
		slept := l.Sleep(sleepCtx, min(retryEvery, left))
		select {
		case keep := <-answers:
			if !keep {
				return fmt.Sprintf("%s: lookup skipped by the user, not reachable: %v", t.Name, err), nil
			}
			sleepCtx, answers = ctx, nil
		default:
			if slept != nil {
				return "", slept
			}
		}
		if err = l.Reach(ctx, t.URL); err == nil {
			l.Logf("%s is reachable, looking up changes", t.Name)
			return "", nil
		}
	}
}

// ask asks whether to keep waiting for t in the background, until the deadline at
// most. The answer, true with none, is sent on the channel and then cancels the
// returned context; stop withdraws the question and waits for the ask to end.
func (l Lookup) ask(ctx context.Context, t Target) (answered context.Context, answers <-chan bool, stop func()) {
	askCtx, withdraw := context.WithDeadline(ctx, l.Deadline)
	answered, wake := context.WithCancel(ctx)
	out := make(chan bool, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		keep, err := l.Asker.KeepWaiting(askCtx, t.Name)
		out <- keep || err != nil
		wake()
	}()
	return answered, out, func() {
		withdraw()
		<-done
		wake()
	}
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

// ownBranches returns the branches whose remote is on h.
func ownBranches(h host.Host, branches []host.Branch) []host.Branch {
	var out []host.Branch
	for _, b := range branches {
		if h.Owns(b.Remote) {
			out = append(out, b)
		}
	}
	return out
}
