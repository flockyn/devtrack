package cli

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
)

func TestRmAppendsNoteRemoved(t *testing.T) {
	s := useNotes(t, "")
	_, err := run(t, "dev", "add", "Lunch 12:00-13:00", "--date", "2026-11-30")
	require.NoError(t, err)
	note := day(t, s, "2026-11-30")[0]
	path := s.Path(note.Time)
	before, err := os.ReadFile(path)
	require.NoError(t, err)

	out, err := run(t, "dev", "rm", strings.ToUpper(note.ID[:8]))
	require.NoError(t, err)
	assert.Equal(t, "Removed "+note.ID[:8]+"  2026-11-30  12:00-13:00  work  Lunch\n", out)
	assert.Empty(t, day(t, s, "2026-11-30"))

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(string(after), string(before)), "the day file is only appended to")
	assert.Contains(t, string(after[len(before):]), `"type":"note_removed"`)
	assert.Contains(t, string(after[len(before):]), `"target":"`+note.ID+`"`)
}

func TestRmUnknownID(t *testing.T) {
	useNotes(t, "")
	_, err := run(t, "dev", "rm", "abcd1234")
	assert.EqualError(t, err, `no manual entry with id abcd1234; "devtrack list --date YYYY-MM-DD" shows a day's ids`)
}

func TestRmTwiceFails(t *testing.T) {
	s := useNotes(t, "")
	_, err := run(t, "dev", "add", "Once", "--date", "2026-12-01")
	require.NoError(t, err)
	id := day(t, s, "2026-12-01")[0].ID
	_, err = run(t, "dev", "rm", id)
	require.NoError(t, err)
	_, err = run(t, "dev", "rm", id)
	assert.ErrorContains(t, err, "no manual entry with id "+id)
}

func TestRmRejectsMalformedID(t *testing.T) {
	useNotes(t, "")
	for _, id := range []string{"abc", "xyz12345", "0123456789abcdef0", ""} {
		_, err := run(t, "dev", "rm", id)
		assert.ErrorContains(t, err, "is not an entry id", id)
	}
}

func TestRmRefusesGitEvents(t *testing.T) {
	s := useNotes(t, "")
	c := event.Event{Type: event.Commit, Time: time.Date(2026, 12, 1, 9, 0, 0, 0, jakarta), Repo: "app", SHA: "abc"}.Sealed()
	require.NoError(t, s.Append(context.Background(), c))
	_, err := run(t, "dev", "rm", c.ID)
	assert.EqualError(t, err, c.ID[:8]+" is a Git commit event; only manual entries can be removed")
}

func TestRmAmbiguousPrefix(t *testing.T) {
	s := useNotes(t, "")
	var a, b event.Event
	// Find two notes whose ids share the first 4 characters.
	seen := map[string]event.Event{}
	for i := 0; a.ID == ""; i++ {
		e := event.Event{Type: event.Note, Time: time.Date(2026, 12, 1, 9, 0, i, 0, jakarta), Kind: "work", Text: "n"}.Sealed()
		if prev, ok := seen[e.ID[:4]]; ok {
			a, b = prev, e
		}
		seen[e.ID[:4]] = e
	}
	require.NoError(t, s.Append(context.Background(), a, b))
	_, err := run(t, "dev", "rm", a.ID[:4])
	assert.ErrorContains(t, err, "matches 2 entries")
	assert.Len(t, day(t, s, "2026-12-01"), 2)
}

func TestRmRefusesANoteOfAnArchivedYear(t *testing.T) {
	s := useArchived2025(t)
	note := event.Event{Type: event.Note, Time: time.Date(2025, 12, 1, 9, 0, 0, 0, jakarta), Kind: "work", Text: "Lunch"}.Sealed()
	require.NoError(t, s.Append(context.Background(), note))

	_, err := run(t, "dev", "rm", note.ID[:8])

	assert.EqualError(t, err, archived2025)
	assert.Len(t, day(t, s, "2025-12-01"), 1)
}
