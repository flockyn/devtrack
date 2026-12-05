package pipeline_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/plugin/host"
	mocks "github.com/flockyn/devtrack/test/mocks/host"
	outputmocks "github.com/flockyn/devtrack/test/mocks/output"
)

var day = time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)

const remote = "git@gitlab.example.com:team/app.git"

func dayEvents() []event.Event {
	return []event.Event{
		{Type: event.Commit, Remote: remote, Branch: "feature"},
		{Type: event.Push, Remote: remote, Branch: "feature"},
		{Type: event.Commit, Remote: remote, Branch: "fix"},
		{Type: event.Note, Text: "standup"},
	}
}

// owning returns a host that owns every remote.
func owning(t *testing.T) *mocks.MockHost {
	h := mocks.NewMockHost(t)
	h.EXPECT().Owns(mock.Anything).Return(true).Maybe()
	return h
}

// stranger returns a host that owns none of the remotes.
func stranger(t *testing.T) *mocks.MockHost {
	h := mocks.NewMockHost(t)
	h.EXPECT().Owns(mock.Anything).Return(false).Maybe()
	return h
}

func TestLookupReturnsTheChangesOfEveryHost(t *testing.T) {
	branches := []host.Branch{{Remote: remote, Name: "feature"}, {Remote: remote, Name: "fix"}}
	first, second := owning(t), owning(t)
	first.EXPECT().Changes(mock.Anything, day, branches).Return([]host.Change{{Number: 1}}, nil)
	second.EXPECT().Changes(mock.Anything, day, branches).Return([]host.Change{{Number: 2}}, nil)
	l := pipeline.Lookup{Hosts: []pipeline.Target{{Host: first}, {Host: second}}}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}, {Number: 2}}, got.Changes)
	assert.Empty(t, got.Notes)
}

const vpnURL = "https://gitlab.example.com"

var start = time.Date(2026, 3, 2, 17, 0, 0, 0, time.UTC)

// fake is the network and clock of a lookup: hosts answer after the given
// number of failed checks, and sleeping moves the clock forward at once.
type fake struct {
	now      time.Time
	failures int
	checked  []string
}

func (f *fake) reach(_ context.Context, rawURL string) error {
	f.checked = append(f.checked, rawURL)
	if len(f.checked) <= f.failures {
		return errors.New("dial tcp: i/o timeout")
	}
	return nil
}

func (f *fake) sleep(_ context.Context, d time.Duration) error {
	f.now = f.now.Add(d)
	return nil
}

// vpnLookup returns a lookup of hosts on a fake network that answers after
// failures checks, with the wait deadline two hours from start.
func vpnLookup(failures int, hosts ...pipeline.Target) (pipeline.Lookup, *fake) {
	f := &fake{now: start, failures: failures}
	return pipeline.Lookup{
		Hosts:    hosts,
		Deadline: start.Add(2 * time.Hour),
		Reach:    f.reach,
		Now:      func() time.Time { return f.now },
		Sleep:    f.sleep,
	}, f
}

// vpnHost returns h as a host that needs the VPN.
func vpnHost(h host.Host) pipeline.Target {
	return pipeline.Target{Name: "gitlab", URL: vpnURL, VPN: true, Host: h}
}

func TestLookupWaitsForAHostBehindAVPNUntilItIsReachable(t *testing.T) {
	h := owning(t)
	l, f := vpnLookup(3, vpnHost(h))
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).
		Run(func(context.Context, time.Time, []host.Branch) {
			assert.Len(t, f.checked, 4, "looked up only once reachable")
		}).
		Return([]host.Change{{Number: 1}}, nil)

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}}, got.Changes)
	assert.Empty(t, got.Notes)
	assert.Equal(t, []string{vpnURL, vpnURL, vpnURL, vpnURL}, f.checked)
	assert.Equal(t, start.Add(3*time.Minute), f.now, "stopped waiting as soon as it was reachable")
}

func TestLookupSkipsAHostStillUnreachableAtTheDeadline(t *testing.T) {
	open := owning(t)
	open.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{{Number: 2}}, nil)
	l, f := vpnLookup(100, vpnHost(owning(t)), pipeline.Target{Name: "github", Host: open})
	l.Deadline = start.Add(90 * time.Second)

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 2}}, got.Changes, "carried on with the other hosts")
	assert.Equal(t, []string{
		"gitlab: lookup skipped, not reachable by the wait deadline 17:01: dial tcp: i/o timeout",
	}, got.Notes)
	assert.Equal(t, l.Deadline, f.now, "waited no longer than the deadline")
}

func TestLookupSkippedLooksUpNothing(t *testing.T) {
	l := pipeline.Lookup{Skip: true, Hosts: []pipeline.Target{{Name: "gitlab", Host: owning(t)}}}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Empty(t, got.Changes)
	assert.Equal(t, []string{"lookup skipped on request"}, got.Notes)
}

func TestLookupStopsWaitingWhenTheUserSaysSkip(t *testing.T) {
	asker := outputmocks.NewMockAsker(t)
	asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").Return(false, nil).Once()
	l, f := vpnLookup(100, vpnHost(owning(t)))
	l.Asker = asker

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Empty(t, got.Changes)
	assert.Equal(t, []string{"gitlab: lookup skipped by the user, not reachable: dial tcp: i/o timeout"}, got.Notes)
	assert.Equal(t, start, f.now, "did not wait")
}

func TestLookupKeepsWaitingUnlessTheUserSaysSkip(t *testing.T) {
	for name, answer := range map[string]struct {
		keep bool
		err  error
	}{
		"wait":      {keep: true},
		"no answer": {err: context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			asker := outputmocks.NewMockAsker(t)
			asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").Return(answer.keep, answer.err).Once()
			h := owning(t)
			h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{{Number: 1}}, nil)
			l, f := vpnLookup(3, vpnHost(h))
			l.Asker = asker

			got, err := l.Run(context.Background(), day, dayEvents())

			require.NoError(t, err)
			assert.Equal(t, []host.Change{{Number: 1}}, got.Changes)
			assert.Equal(t, start.Add(3*time.Minute), f.now)
		})
	}
}

// listen returns the URL of a local TCP listener, open for the test.
func listen(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	return "http://" + ln.Addr().String()
}

// closedURL returns the URL of a local port nothing listens on.
func closedURL(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, ln.Close())
	return "http://" + ln.Addr().String()
}

func TestLookupDialsTheHostToCheckItIsReachable(t *testing.T) {
	up, down := listen(t), closedURL(t)
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{{Number: 1}}, nil)
	l := pipeline.Lookup{
		Hosts: []pipeline.Target{
			{Name: "up", URL: up, VPN: true, Host: h},
			{Name: "down", URL: down, VPN: true, Host: owning(t)},
		},
		Deadline: time.Now().Add(-time.Minute),
	}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}}, got.Changes)
	require.Len(t, got.Notes, 1)
	assert.Contains(t, got.Notes[0], "down: lookup skipped, not reachable by the wait deadline")
}

func TestLookupStopsWaitingWhenCancelled(t *testing.T) {
	down := closedURL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	l := pipeline.Lookup{
		Hosts:    []pipeline.Target{{Name: "down", URL: down, VPN: true, Host: owning(t)}},
		Deadline: time.Now().Add(time.Hour),
	}

	_, err := l.Run(ctx, day, dayEvents())

	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestLookupDoesNotWaitForAVPNHostWithNoBranchesOfItsOwn(t *testing.T) {
	l, f := vpnLookup(100, vpnHost(stranger(t)))

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Empty(t, got.Changes)
	assert.Empty(t, got.Notes)
	assert.Empty(t, f.checked, "not checked for reachability")
	assert.Equal(t, start, f.now, "did not wait")
}

func TestLookupDoesNotAskAHostWithNoBranchesOfItsOwn(t *testing.T) {
	l := pipeline.Lookup{Hosts: []pipeline.Target{{Name: "github", Host: stranger(t)}}}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Empty(t, got.Changes)
	assert.Empty(t, got.Notes)
}

func TestLookupHandsEachHostOnlyItsOwnBranches(t *testing.T) {
	const other = "git@github.example.com:team/site.git"
	evs := append(dayEvents(), event.Event{Type: event.Push, Remote: other, Branch: "docs"})
	gitlab, github := mocks.NewMockHost(t), mocks.NewMockHost(t)
	gitlab.EXPECT().Owns(mock.Anything).RunAndReturn(func(r string) bool { return r == remote })
	github.EXPECT().Owns(mock.Anything).RunAndReturn(func(r string) bool { return r == other })
	gitlab.EXPECT().Changes(mock.Anything, day, []host.Branch{{Remote: remote, Name: "feature"}, {Remote: remote, Name: "fix"}}).
		Return([]host.Change{{Number: 1}}, nil)
	github.EXPECT().Changes(mock.Anything, day, []host.Branch{{Remote: other, Name: "docs"}}).
		Return([]host.Change{{Number: 2}}, nil)
	l := pipeline.Lookup{Hosts: []pipeline.Target{{Host: gitlab}, {Host: github}}}

	got, err := l.Run(context.Background(), day, evs)

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}, {Number: 2}}, got.Changes)
}

// logged records the lines l logs.
func logged(l *pipeline.Lookup) *[]string {
	lines := &[]string{}
	l.Logf = func(format string, args ...any) {
		*lines = append(*lines, fmt.Sprintf(format, args...))
	}
	return lines
}

const waitingLine = "waiting for gitlab (VPN) until 19:00; connect the VPN or press Ctrl+C"

func TestLookupSaysWhenItStartsWaitingForAVPNHost(t *testing.T) {
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return(nil, nil)
	l, _ := vpnLookup(3, vpnHost(h))
	lines := logged(&l)

	_, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Contains(t, *lines, waitingLine)
}

func TestLookupSaysWhenAVPNHostItWaitedForIsReachable(t *testing.T) {
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return(nil, nil)
	l, _ := vpnLookup(3, vpnHost(h))
	lines := logged(&l)

	_, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []string{waitingLine, "gitlab is reachable, looking up changes"}, *lines)
}

func TestLookupSaysNothingWhenItDoesNotWait(t *testing.T) {
	for name, tc := range map[string]struct {
		failures int
		deadline time.Time
		asked    bool
	}{
		"reachable at once": {deadline: start.Add(2 * time.Hour)},
		"deadline passed":   {failures: 100, deadline: start.Add(-time.Minute)},
		"user says skip":    {failures: 100, deadline: start.Add(2 * time.Hour), asked: true},
	} {
		t.Run(name, func(t *testing.T) {
			h := owning(t)
			h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return(nil, nil).Maybe()
			l, _ := vpnLookup(tc.failures, vpnHost(h))
			l.Deadline = tc.deadline
			if tc.asked {
				asker := outputmocks.NewMockAsker(t)
				asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").Return(false, nil).Once()
				l.Asker = asker
			}
			lines := logged(&l)

			_, err := l.Run(context.Background(), day, dayEvents())

			require.NoError(t, err)
			assert.Empty(t, *lines)
		})
	}
}
