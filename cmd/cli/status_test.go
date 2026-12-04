package cli

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// useStatus records two entries today, one removed today and one on an
// earlier day.
func useStatus(t *testing.T) {
	t.Helper()
	s := useNotes(t, "")
	now := time.Now().In(jakarta)
	removed := event.Event{Type: event.Note, Time: now, Kind: "work", Text: "Dropped"}.Sealed()
	require.NoError(t, s.Append(context.Background(),
		event.Event{Type: event.Note, Time: now, Kind: "work", Text: "Review"},
		event.Event{Type: event.Commit, Time: now, Repo: "app", SHA: "abc", Subject: "Fix"},
		removed, event.Remove(removed, now),
		event.Event{Type: event.Note, Time: time.Date(2020, 1, 2, 9, 0, 0, 0, jakarta), Kind: "work", Text: "Old"},
	))
}

func TestStatusShowsRecordedEvents(t *testing.T) {
	useStatus(t)
	out, err := run(t, "dev", "status")
	require.NoError(t, err)
	assert.Equal(t, "Events today:       2\n"+
		"Since last push:    3 (nothing pushed yet)\n"+
		"Last daily run:     never\n"+
		"Next scheduled run: not scheduled\n", out)
}

func TestStatusJSON(t *testing.T) {
	useStatus(t)
	out, err := run(t, "dev", "status", "--json")
	require.NoError(t, err)
	assert.JSONEq(t, `{"today": 2, "since_last_push": 3, "last_push": null,
		"last_daily_run": null, "next_run": null}`, out)
}

func TestStatusShowsTheNextRun(t *testing.T) {
	useStatus(t)
	s := useScheduler(t)
	s.EXPECT().Installed(mock.Anything).Return(true, nil)
	weekdays := scheduler.Schedule{Days: []string{"mon", "tue", "wed", "thu", "fri"}, Time: "17:00", Location: jakarta}
	next, err := weekdays.Next(time.Now())
	require.NoError(t, err)

	out, err := run(t, "dev", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "Next scheduled run: "+next.Format("Mon 2006-01-02 15:04 MST")+" (the test scheduler)\n")

	out, err = run(t, "dev", "status", "--json")
	require.NoError(t, err)
	assert.Contains(t, out, `"next_run": "`+next.Format(time.RFC3339)+`"`)
}

func TestStatusWithoutTheSchedule(t *testing.T) {
	useStatus(t)
	useScheduler(t).EXPECT().Installed(mock.Anything).Return(false, nil)
	out, err := run(t, "dev", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "Next scheduled run: not scheduled; run devtrack install\n")
}
