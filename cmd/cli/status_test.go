package cli

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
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
