package cli

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
)

func TestListShowsNotesAndGitEvents(t *testing.T) {
	s := useNotes(t, "")
	at := func(h, m int) time.Time { return time.Date(2026, 12, 1, h, m, 0, 0, jakarta) }
	commit := event.Event{
		Type: event.Commit, Time: at(9, 30).UTC(), Repo: "app", Branch: "feature/login",
		SHA: "0123456789abcdef", Subject: "Fix login redirect",
	}.Sealed()
	push := event.Event{Type: event.Push, Time: at(11, 5), Repo: "app", Branch: "main"}.Sealed()
	work := event.Event{Type: event.Note, Time: at(8, 0), Kind: "work", Text: "Review backlog", Project: "app"}.Sealed()
	meeting := event.Event{
		Type: event.Note, Time: at(10, 0), Kind: "meeting", Text: "Planning", TimeFrom: "10:00", TimeTo: "11:00",
	}.Sealed()
	gone := event.Event{Type: event.Note, Time: at(12, 0), Kind: "work", Text: "Lunch"}.Sealed()
	other := event.Event{Type: event.Note, Time: at(12, 0).AddDate(0, 0, 1), Kind: "work", Text: "Tomorrow"}.Sealed()
	require.NoError(t, s.Append(context.Background(), commit, push, work, meeting, gone, other,
		event.Remove(gone, at(13, 0))))

	out, err := run(t, "dev", "list", "--date", "2026-12-01")
	require.NoError(t, err)
	want := "ID        TIME         KIND     ENTRY\n" +
		work.ID[:8] + "  08:00        work     Review backlog #app\n" +
		commit.ID[:8] + "  09:30        commit   app feature/login: Fix login redirect\n" +
		meeting.ID[:8] + "  10:00-11:00  meeting  Planning\n" +
		push.ID[:8] + "  11:05        push     app main\n"
	assert.Equal(t, want, out)
}

func TestListDefaultsToToday(t *testing.T) {
	useNotes(t, "")
	_, err := run(t, "dev", "add", "Today's work")
	require.NoError(t, err)
	out, err := run(t, "dev", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "work  Today's work\n")
}

func TestListEmptyDay(t *testing.T) {
	useNotes(t, "")
	out, err := run(t, "dev", "list", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.Equal(t, "No entries on 2026-12-01\n", out)
}

func TestListRejectsInvalidDate(t *testing.T) {
	useNotes(t, "")
	_, err := run(t, "dev", "list", "--date", "tomorrow")
	assert.EqualError(t, err, `invalid date "tomorrow": use YYYY-MM-DD`)
}

func TestShortID(t *testing.T) {
	assert.Equal(t, "0123abcd", shortID("0123abcdef456789"))
	assert.Equal(t, "abc", shortID("abc"))
}

func TestDescribe(t *testing.T) {
	tests := []struct {
		e    event.Event
		want string
	}{
		{event.Event{Type: event.Note, Text: "Plan"}, "Plan"},
		{event.Event{Type: event.Note, Text: "Plan", Project: "app"}, "Plan #app"},
		{event.Event{Type: event.Commit, Repo: "app", Subject: "Fix"}, "app: Fix"},
		{event.Event{Type: event.Commit, Subject: "Fix"}, "Fix"},
		{event.Event{Type: event.Checkout, Repo: "app", Branch: "main"}, "app main"},
		{event.Event{Type: event.Rewrite}, ""},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, describe(tt.e))
	}
}

func TestWhenAndKind(t *testing.T) {
	at := time.Date(2026, 12, 1, 2, 5, 0, 0, time.UTC)
	assert.Equal(t, "09:05", when(event.Event{Type: event.Commit, Time: at}, jakarta))
	assert.Equal(t, "09:00-10:00", when(event.Event{Type: event.Note, Time: at, TimeFrom: "09:00", TimeTo: "10:00"}, jakarta))
	assert.Equal(t, "commit", kind(event.Event{Type: event.Commit, Kind: "ignored"}))
	assert.Equal(t, "blocker", kind(event.Event{Type: event.Note, Kind: "blocker"}))
}
