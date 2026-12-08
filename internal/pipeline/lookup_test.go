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

func TestLookupNamesTheProjectOfARepoWithAnAliasAfterTheAlias(t *testing.T) {
	const web = "git@gitlab.example.com:team/web.git"
	evs := []event.Event{
		{Type: event.Push, Repo: "Shop", Remote: remote, Branch: "feature"},
		{Type: event.Push, Repo: "web", Remote: web, Branch: "fix"},
	}
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{
		{Number: 1, Project: "Shop App", Branch: host.Branch{Remote: remote, Name: "feature"}},
		{Number: 2, Project: "Web App", Branch: host.Branch{Remote: web, Name: "fix"}},
	}, nil)
	l := pipeline.Lookup{Hosts: []pipeline.Target{{Host: h}}, Aliases: map[string]string{"~/code/shop": "Shop"}}

	got, err := l.Run(context.Background(), day, evs)

	require.NoError(t, err)
	assert.Equal(t, []string{"Shop", "Web App"}, []string{got.Changes[0].Project, got.Changes[1].Project})
}

func TestLookupAddsTheUsersOwnRequestsOfAHostWithMineOnce(t *testing.T) {
	pushed := host.Change{Number: 1, URL: "https://gitlab.example.com/team/app/-/merge_requests/1",
		Branch: host.Branch{Remote: remote, Name: "feature"}}
	mineRemote := "https://gitlab.example.com/team/app.git"
	again := host.Change{Number: 1, URL: pushed.URL, Branch: host.Branch{Remote: mineRemote, Name: "feature"}, Role: host.RoleAuthor}
	reviewed := host.Change{Number: 7, URL: "https://gitlab.example.com/team/api/-/merge_requests/7",
		Branch: host.Branch{Remote: "https://gitlab.example.com/team/api.git", Name: "fix/limit"}, Role: host.RoleReviewer}
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{pushed}, nil)
	h.EXPECT().Mine(mock.Anything, day).Return([]host.Change{again, reviewed}, nil).Once()
	l := pipeline.Lookup{Hosts: []pipeline.Target{{Host: h, Mine: true}}}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{pushed, reviewed}, got.Changes)
	assert.Equal(t, []host.Branch{
		{Remote: remote, Name: "feature"}, {Remote: remote, Name: "fix"}, again.Branch, reviewed.Branch,
	}, got.Looked, "the records of both lookups are replaced on the next run")
}

func TestLookupAsksAHostWithMineWithoutBranchesOnIt(t *testing.T) {
	h := stranger(t)
	h.EXPECT().Mine(mock.Anything, day).Return([]host.Change{{Number: 7, URL: "https://github.example.com/team/web/pull/7"}}, nil)
	l := pipeline.Lookup{Hosts: []pipeline.Target{{Host: h, Mine: true}}}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 7, URL: "https://github.example.com/team/web/pull/7"}}, got.Changes)
}

func TestLookupWithoutMineMakesNoExtraRequest(t *testing.T) {
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return(nil, nil)
	l := pipeline.Lookup{Hosts: []pipeline.Target{{Host: h}, {Host: stranger(t)}}}

	_, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	h.AssertNotCalled(t, "Mine", mock.Anything, mock.Anything)
}

const vpnURL = "https://gitlab.example.com"

var start = time.Date(2026, 3, 2, 17, 0, 0, 0, time.UTC)

// fake is the network and clock of a lookup: hosts answer after the given
// number of failed checks, and sleeping moves the clock forward at once.
// The sleep after check holdAt instead closes held and lasts until ctx is
// done, or a while at most.
type fake struct {
	now      time.Time
	failures int
	checked  []string
	holdAt   int
	held     chan struct{}
}

func (f *fake) reach(_ context.Context, rawURL string) error {
	f.checked = append(f.checked, rawURL)
	if len(f.checked) <= f.failures {
		return errors.New("dial tcp: i/o timeout")
	}
	return nil
}

func (f *fake) sleep(ctx context.Context, d time.Duration) error {
	if f.holdAt > 0 && len(f.checked) == f.holdAt {
		f.holdAt = 0
		close(f.held)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
			return nil
		}
	}
	f.now = f.now.Add(d)
	return nil
}

// vpnLookup returns a lookup of hosts on a fake network that answers after
// failures checks, with the wait deadline two hours from start.
func vpnLookup(failures int, hosts ...pipeline.Target) (pipeline.Lookup, *fake) {
	f := &fake{now: start, failures: failures, held: make(chan struct{})}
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

func TestLookupWaitsForAndSkipsAHostWithMineOnceForBothLookups(t *testing.T) {
	gitlab := vpnHost(owning(t))
	gitlab.Mine = true
	l, f := vpnLookup(100, gitlab)
	l.Deadline = start.Add(90 * time.Second)

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Empty(t, got.Changes)
	assert.Equal(t, []string{
		"gitlab: lookup skipped, not reachable by the wait deadline 17:01: dial tcp: i/o timeout",
	}, got.Notes)
	assert.Equal(t, []string{vpnURL, vpnURL, vpnURL}, f.checked, "one wait: a check, then one a minute until the deadline")
}

func TestLookupWaitsOnceForAHostWithMineWithoutBranchesOnIt(t *testing.T) {
	h := stranger(t)
	h.EXPECT().Mine(mock.Anything, day).Return([]host.Change{{Number: 7}}, nil)
	gitlab := vpnHost(h)
	gitlab.Mine = true
	l, f := vpnLookup(2, gitlab)

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 7}}, got.Changes)
	assert.Equal(t, []string{vpnURL, vpnURL, vpnURL}, f.checked)
}

func TestLookupWithoutADeadlineSkipsAnUnreachableHostAtOnce(t *testing.T) {
	l, f := vpnLookup(100, vpnHost(owning(t)))
	l.Deadline = time.Time{}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []string{"gitlab: lookup skipped, not reachable: dial tcp: i/o timeout"}, got.Notes)
	assert.Equal(t, start, f.now, "did not wait")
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
	f.holdAt = 1
	l.Asker = asker

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Empty(t, got.Changes)
	assert.Equal(t, []string{"gitlab: lookup skipped by the user, not reachable: dial tcp: i/o timeout"}, got.Notes)
	assert.Equal(t, start, f.now, "did not wait")
}

// answerOnHold returns an asker that answers keep once f holds a sleep, or
// gives no answer after a while.
func answerOnHold(t *testing.T, f *fake, keep bool) *outputmocks.MockAsker {
	asker := outputmocks.NewMockAsker(t)
	asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").
		RunAndReturn(func(context.Context, string) (bool, error) {
			select {
			case <-f.held:
				return keep, nil
			case <-time.After(2 * time.Second):
				return false, context.DeadlineExceeded
			}
		}).Once()
	return asker
}

func TestLookupChecksTheHostWhileTheQuestionIsOpen(t *testing.T) {
	h := owning(t)
	l, f := vpnLookup(3, vpnHost(h))
	f.now = time.Now()
	l.Deadline = f.now.Add(2 * time.Hour)
	var asked error
	asker := outputmocks.NewMockAsker(t)
	asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").
		RunAndReturn(func(ctx context.Context, _ string) (bool, error) {
			select {
			case <-ctx.Done():
				asked = ctx.Err()
			case <-time.After(2 * time.Second):
			}
			return true, nil
		}).Once()
	l.Asker = asker
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{{Number: 1}}, nil)
	begun := f.now

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}}, got.Changes)
	assert.Equal(t, begun.Add(3*time.Minute), f.now, "looked up as soon as it was reachable")
	assert.ErrorIs(t, asked, context.Canceled, "withdrew the question")
}

func TestLookupStopsCheckingWhenTheUserSaysSkipLater(t *testing.T) {
	l, f := vpnLookup(100, vpnHost(owning(t)))
	f.holdAt = 3
	l.Asker = answerOnHold(t, f, false)

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Empty(t, got.Changes)
	assert.Equal(t, []string{"gitlab: lookup skipped by the user, not reachable: dial tcp: i/o timeout"}, got.Notes)
	assert.Len(t, f.checked, 3, "checked until the answer")
	assert.Equal(t, start.Add(2*time.Minute), f.now)
}

func TestLookupGoesOnCheckingWhenTheUserSaysKeepWaiting(t *testing.T) {
	h := owning(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{{Number: 1}}, nil)
	l, f := vpnLookup(5, vpnHost(h))
	f.holdAt = 2
	l.Asker = answerOnHold(t, f, true)
	lines := logged(&l)

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}}, got.Changes)
	assert.Len(t, f.checked, 6, "checked on after the answer until reachable")
	assert.Equal(t, start.Add(4*time.Minute), f.now)
	assert.Equal(t, []string{waitingLine, "gitlab is reachable, looking up changes"}, *lines)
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
	}{
		"reachable at once": {deadline: start.Add(2 * time.Hour)},
		"deadline passed":   {failures: 100, deadline: start.Add(-time.Minute)},
	} {
		t.Run(name, func(t *testing.T) {
			h := owning(t)
			h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return(nil, nil).Maybe()
			l, _ := vpnLookup(tc.failures, vpnHost(h))
			l.Deadline = tc.deadline
			lines := logged(&l)

			_, err := l.Run(context.Background(), day, dayEvents())

			require.NoError(t, err)
			assert.Empty(t, *lines)
		})
	}
}

func TestLookupSaysItWaitsWhileTheQuestionIsOpen(t *testing.T) {
	l, f := vpnLookup(100, vpnHost(owning(t)))
	f.holdAt = 1
	asker := outputmocks.NewMockAsker(t)
	asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").Return(false, nil).Once()
	l.Asker = asker
	lines := logged(&l)

	_, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []string{waitingLine}, *lines)
}

func TestLookupListsOnlyTheBranchesOfHostsThatAnswered(t *testing.T) {
	const other = "git@github.example.com:team/web.git"
	evs := append(dayEvents(), event.Event{Type: event.Commit, Remote: other, Branch: "main"})
	gitlab, github := mocks.NewMockHost(t), mocks.NewMockHost(t)
	gitlab.EXPECT().Owns(mock.Anything).RunAndReturn(func(r string) bool { return r == remote }).Maybe()
	github.EXPECT().Owns(mock.Anything).RunAndReturn(func(r string) bool { return r == other }).Maybe()
	github.EXPECT().Changes(mock.Anything, day, mock.Anything).Return(nil, nil)
	l, _ := vpnLookup(100, vpnHost(gitlab), pipeline.Target{Name: "github", Host: github})
	l.Deadline = start.Add(90 * time.Second)

	got, err := l.Run(context.Background(), day, evs)

	require.NoError(t, err)
	assert.Equal(t, []host.Branch{{Remote: other, Name: "main"}}, got.Looked)
}
