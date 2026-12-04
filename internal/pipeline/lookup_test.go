package pipeline_test

import (
	"context"
	"errors"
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

func TestLookupReturnsTheChangesOfEveryHost(t *testing.T) {
	branches := []host.Branch{{Remote: remote, Name: "feature"}, {Remote: remote, Name: "fix"}}
	first, second := mocks.NewMockHost(t), mocks.NewMockHost(t)
	first.EXPECT().Changes(mock.Anything, day, branches).Return([]host.Change{{Number: 1}}, nil)
	second.EXPECT().Changes(mock.Anything, day, branches).Return([]host.Change{{Number: 2}}, nil)
	l := pipeline.Lookup{Hosts: []pipeline.Target{{Host: first}, {Host: second}}}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}, {Number: 2}}, got.Changes)
	assert.Empty(t, got.Notes)
}

const vpnURL = "https://gitlab.example.com"

// clock is a fake clock whose sleep moves it forward at once.
type clock struct {
	now    time.Time
	sleeps int
}

func (c *clock) Now() time.Time { return c.now }

func (c *clock) Sleep(_ context.Context, d time.Duration) error {
	c.now = c.now.Add(d)
	c.sleeps++
	return nil
}

// reachAfter returns a reachability check that fails n times, then succeeds.
func reachAfter(n int, checked *[]string) func(context.Context, string) error {
	return func(_ context.Context, rawURL string) error {
		*checked = append(*checked, rawURL)
		if len(*checked) <= n {
			return errors.New("dial tcp: i/o timeout")
		}
		return nil
	}
}

func TestLookupWaitsForAHostBehindAVPNUntilItIsReachable(t *testing.T) {
	start := time.Date(2026, 3, 2, 17, 0, 0, 0, time.UTC)
	c := &clock{now: start}
	var checked []string
	h := mocks.NewMockHost(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).
		Run(func(context.Context, time.Time, []host.Branch) {
			assert.Len(t, checked, 4, "looked up only once reachable")
		}).
		Return([]host.Change{{Number: 1}}, nil)
	l := pipeline.Lookup{
		Hosts:    []pipeline.Target{{Name: "gitlab", URL: vpnURL, VPN: true, Host: h}},
		Deadline: start.Add(2 * time.Hour),
		Reach:    reachAfter(3, &checked),
		Now:      c.Now,
		Sleep:    c.Sleep,
	}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}}, got.Changes)
	assert.Empty(t, got.Notes)
	assert.Equal(t, []string{vpnURL, vpnURL, vpnURL, vpnURL}, checked)
	assert.Equal(t, 3, c.sleeps, "stopped waiting as soon as it was reachable")
	assert.True(t, c.now.Before(l.Deadline))
}

func TestLookupSkipsAHostStillUnreachableAtTheDeadline(t *testing.T) {
	start := time.Date(2026, 3, 2, 17, 0, 0, 0, time.UTC)
	c := &clock{now: start}
	var checked []string
	open := mocks.NewMockHost(t)
	open.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{{Number: 2}}, nil)
	l := pipeline.Lookup{
		Hosts: []pipeline.Target{
			{Name: "gitlab", URL: vpnURL, VPN: true, Host: mocks.NewMockHost(t)},
			{Name: "github", Host: open},
		},
		Deadline: start.Add(90 * time.Second),
		Reach:    reachAfter(100, &checked),
		Now:      c.Now,
		Sleep:    c.Sleep,
	}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 2}}, got.Changes, "carried on with the other hosts")
	assert.Equal(t, []string{
		"gitlab: lookup skipped, not reachable by the wait deadline 17:01: dial tcp: i/o timeout",
	}, got.Notes)
	assert.Equal(t, l.Deadline, c.now, "waited no longer than the deadline")
}

func TestLookupSkippedLooksUpNothing(t *testing.T) {
	l := pipeline.Lookup{Skip: true, Hosts: []pipeline.Target{{Name: "gitlab", Host: mocks.NewMockHost(t)}}}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Empty(t, got.Changes)
	assert.Equal(t, []string{"lookup skipped on request"}, got.Notes)
}

func TestLookupStopsWaitingWhenTheUserSaysSkip(t *testing.T) {
	start := time.Date(2026, 3, 2, 17, 0, 0, 0, time.UTC)
	c := &clock{now: start}
	var checked []string
	asker := outputmocks.NewMockAsker(t)
	asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").Return(false, nil).Once()
	l := pipeline.Lookup{
		Hosts:    []pipeline.Target{{Name: "gitlab", URL: vpnURL, VPN: true, Host: mocks.NewMockHost(t)}},
		Deadline: start.Add(2 * time.Hour),
		Asker:    asker,
		Reach:    reachAfter(100, &checked),
		Now:      c.Now,
		Sleep:    c.Sleep,
	}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Empty(t, got.Changes)
	assert.Equal(t, []string{"gitlab: lookup skipped by the user, not reachable: dial tcp: i/o timeout"}, got.Notes)
	assert.Zero(t, c.sleeps)
}

func TestLookupKeepsWaitingWhenTheUserSaysWait(t *testing.T) {
	start := time.Date(2026, 3, 2, 17, 0, 0, 0, time.UTC)
	c := &clock{now: start}
	var checked []string
	asker := outputmocks.NewMockAsker(t)
	asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").Return(true, nil).Once()
	h := mocks.NewMockHost(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{{Number: 1}}, nil)
	l := pipeline.Lookup{
		Hosts:    []pipeline.Target{{Name: "gitlab", URL: vpnURL, VPN: true, Host: h}},
		Deadline: start.Add(2 * time.Hour),
		Asker:    asker,
		Reach:    reachAfter(3, &checked),
		Now:      c.Now,
		Sleep:    c.Sleep,
	}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}}, got.Changes)
	assert.Equal(t, 3, c.sleeps)
}

func TestLookupKeepsWaitingWhenTheUserGivesNoAnswer(t *testing.T) {
	start := time.Date(2026, 3, 2, 17, 0, 0, 0, time.UTC)
	c := &clock{now: start}
	var checked []string
	asker := outputmocks.NewMockAsker(t)
	asker.EXPECT().KeepWaiting(mock.Anything, "gitlab").Return(false, context.DeadlineExceeded).Once()
	h := mocks.NewMockHost(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{{Number: 1}}, nil)
	l := pipeline.Lookup{
		Hosts:    []pipeline.Target{{Name: "gitlab", URL: vpnURL, VPN: true, Host: h}},
		Deadline: start.Add(2 * time.Hour),
		Asker:    asker,
		Reach:    reachAfter(3, &checked),
		Now:      c.Now,
		Sleep:    c.Sleep,
	}

	got, err := l.Run(context.Background(), day, dayEvents())

	require.NoError(t, err)
	assert.Equal(t, []host.Change{{Number: 1}}, got.Changes)
}

// listen returns the URL of a local TCP listener, and a func that closes it.
func listen(t *testing.T) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	return "http://" + ln.Addr().String(), func() { _ = ln.Close() }
}

func TestLookupDialsTheHostToCheckItIsReachable(t *testing.T) {
	up, _ := listen(t)
	down, closeDown := listen(t)
	closeDown()
	h := mocks.NewMockHost(t)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{{Number: 1}}, nil)
	l := pipeline.Lookup{
		Hosts: []pipeline.Target{
			{Name: "up", URL: up, VPN: true, Host: h},
			{Name: "down", URL: down, VPN: true, Host: mocks.NewMockHost(t)},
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
	down, closeDown := listen(t)
	closeDown()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	l := pipeline.Lookup{
		Hosts:    []pipeline.Target{{Name: "down", URL: down, VPN: true, Host: mocks.NewMockHost(t)}},
		Deadline: time.Now().Add(time.Hour),
	}

	_, err := l.Run(ctx, day, dayEvents())

	assert.ErrorIs(t, err, context.DeadlineExceeded)
}
