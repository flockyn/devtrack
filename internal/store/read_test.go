package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/test/fixtures"
)

func encodeLines(t *testing.T, evs []event.Event) []byte {
	t.Helper()
	var buf bytes.Buffer
	for _, e := range evs {
		b, err := json.Marshal(e)
		require.NoError(t, err)
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

func writeDay(t *testing.T, s *Store, day time.Time, b []byte) {
	t.Helper()
	path := s.Path(day)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, b, 0o600))
}

func TestDayFoldsFixture(t *testing.T) {
	s := New(testPaths(t), jakarta)
	day := at(1, 12, 0)
	writeDay(t, s, day, fixtures.Events(t, "day.input.jsonl"))
	got, err := s.Day(t.Context(), day)
	require.NoError(t, err)
	fixtures.AssertEvents(t, "day.golden.jsonl", encodeLines(t, got))
}

func TestDayAcceptsCRLF(t *testing.T) {
	s := New(testPaths(t), jakarta)
	day := at(1, 12, 0)
	in := strings.ReplaceAll(string(fixtures.Events(t, "day.input.jsonl")), "\n", "\r\n")
	writeDay(t, s, day, []byte(in))
	got, err := s.Day(t.Context(), day)
	require.NoError(t, err)
	fixtures.AssertEvents(t, "day.golden.jsonl", encodeLines(t, got))
}

func TestDayMissingFile(t *testing.T) {
	got, err := New(testPaths(t), jakarta).Day(t.Context(), at(1, 0, 0))
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestDayReplayedAppendsDoNotDuplicate(t *testing.T) {
	s := New(testPaths(t), jakarta)
	a, b := newCommit("abc", at(1, 11, 0)), newNote("standup", at(1, 9, 0))
	for range 3 {
		require.NoError(t, s.Append(t.Context(), a, b))
	}
	got, err := s.Day(t.Context(), a.Time)
	require.NoError(t, err)
	assert.Equal(t, []string{b.ComputeID(), a.ComputeID()}, ids(got))
}

func TestDayKeepsCheckoutsOfOneCommitOnDifferentBranches(t *testing.T) {
	s := New(testPaths(t), jakarta)
	feat := event.Event{Type: event.Checkout, Time: at(1, 11, 0), Repo: "app", SHA: "abc", Branch: "feat"}
	main := feat
	main.Branch = "main"
	require.NoError(t, s.Append(t.Context(), feat, main))
	got, err := s.Day(t.Context(), feat.Time)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.ElementsMatch(t, []string{"feat", "main"}, []string{got[0].Branch, got[1].Branch})
}

func TestDayUsesStoreZone(t *testing.T) {
	s := New(testPaths(t), jakarta)
	late := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC) // 01:00 on Dec 1 in WIB
	require.NoError(t, s.Append(t.Context(), newNote("late", late)))
	got, err := s.Day(t.Context(), at(1, 12, 0))
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.True(t, late.Equal(got[0].Time))
}

func TestDayWaitsForLock(t *testing.T) {
	p := testPaths(t)
	require.NoError(t, os.MkdirAll(p.State, 0o700))
	held, err := platform.Lock(t.Context(), filepath.Join(p.State, LockFileName))
	require.NoError(t, err)
	defer func() { _ = held.Close() }()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = New(p, jakarta).Day(ctx, at(1, 0, 0))
	require.ErrorIs(t, err, context.Canceled)
}

func TestDayOpenError(t *testing.T) {
	s := New(testPaths(t), jakarta)
	day := at(1, 0, 0)
	require.NoError(t, os.MkdirAll(s.Path(day), 0o700))
	_, err := s.Day(t.Context(), day)
	require.Error(t, err)
}

func TestFindSearchesEveryDay(t *testing.T) {
	s := New(testPaths(t), jakarta)
	n1, n2 := newNote("first", at(1, 9, 0)).Sealed(), newNote("second", at(3, 9, 0)).Sealed()
	gone := newNote("gone", at(2, 9, 0)).Sealed()
	c := newCommit("abc", at(2, 10, 0)).Sealed()
	require.NoError(t, s.Append(t.Context(), n2, gone, c, n1, event.Remove(gone, at(4, 8, 0))))

	got, err := s.Find(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, []string{n1.ID, c.ID, n2.ID}, ids(got))

	got, err = s.Find(t.Context(), n2.ID[:6])
	require.NoError(t, err)
	assert.Equal(t, []string{n2.ID}, ids(got))
	assert.Equal(t, "second", got[0].Text)

	got, err = s.Find(t.Context(), gone.ID)
	require.NoError(t, err)
	assert.Empty(t, got, "removed notes are not found")
}

func TestFindAppliesUpdates(t *testing.T) {
	s := New(testPaths(t), jakarta)
	n := newNote("draft", at(1, 9, 0)).Sealed()
	changed := n
	changed.Text = "final"
	require.NoError(t, s.Append(t.Context(), n, event.Update(n, changed, at(1, 10, 0))))

	got, err := s.Find(t.Context(), n.ID)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "final", got[0].Text)
}

func TestFindSkipsOtherFiles(t *testing.T) {
	s := New(testPaths(t), jakarta)
	n := newNote("kept", at(1, 9, 0)).Sealed()
	require.NoError(t, s.Append(t.Context(), n))
	day := filepath.Dir(s.Path(n.Time))
	other := encodeLines(t, []event.Event{newNote("other", at(1, 10, 0)).Sealed()})
	require.NoError(t, os.WriteFile(filepath.Join(day, "01.remote.jsonl"), other, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(day, "notes.jsonl"), other, 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(day, "02.jsonl"), 0o700))

	got, err := s.Find(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, []string{n.ID}, ids(got))
}

func TestFindEmptyStore(t *testing.T) {
	got, err := New(testPaths(t), jakarta).Find(t.Context(), "")
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestFindWaitsForLock(t *testing.T) {
	p := testPaths(t)
	require.NoError(t, os.MkdirAll(p.State, 0o700))
	held, err := platform.Lock(t.Context(), filepath.Join(p.State, LockFileName))
	require.NoError(t, err)
	defer func() { _ = held.Close() }()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = New(p, jakarta).Find(ctx, "")
	require.ErrorIs(t, err, context.Canceled)
}

func TestLastWrite(t *testing.T) {
	s := New(testPaths(t), jakarta)
	got, err := s.LastWrite(context.Background())
	require.NoError(t, err)
	assert.True(t, got.IsZero(), "no day files")

	require.NoError(t, s.Append(context.Background(), newNote("a", at(1, 9, 0)), newNote("b", at(2, 9, 0))))
	later := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	require.NoError(t, os.Chtimes(s.Path(at(1, 9, 0)), later, later))
	got, err = s.LastWrite(context.Background())
	require.NoError(t, err)
	assert.True(t, later.Equal(got), "got %s", got)
}

func TestDayChangedIsTheLatestWriteOfTheDaysEventsOrDiffs(t *testing.T) {
	s := New(testPaths(t), jakarta)
	got, err := s.DayChanged(context.Background(), at(1, 9, 0))
	require.NoError(t, err)
	assert.True(t, got.IsZero(), "no day files")

	require.NoError(t, s.Append(context.Background(), newNote("a", at(1, 9, 0)), newNote("b", at(2, 9, 0))))
	require.NoError(t, s.AppendDiffs(context.Background(), at(1, 9, 0), diffs.Record{V: 1, Repo: "app", SHA: "aaaaaaa"}))
	events, later := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), time.Date(2030, 1, 2, 4, 0, 0, 0, time.UTC)
	require.NoError(t, os.Chtimes(s.Path(at(1, 9, 0)), events, events))
	require.NoError(t, os.Chtimes(s.DiffsPath(at(1, 9, 0)), later, later))
	got, err = s.DayChanged(context.Background(), at(1, 9, 0))
	require.NoError(t, err)
	assert.True(t, later.Equal(got), "got %s", got)

	require.NoError(t, os.Chtimes(s.Path(at(2, 9, 0)), later.Add(time.Hour), later.Add(time.Hour)))
	got, err = s.DayChanged(context.Background(), at(1, 9, 0))
	require.NoError(t, err)
	assert.True(t, later.Equal(got), "another day's write does not count: got %s", got)
}

func TestDecodeSkipsBadLines(t *testing.T) {
	good := newNote("ok", at(1, 9, 0)).Sealed()
	in := string(encodeLines(t, []event.Event{good})) +
		"\n   \nnot json\n" + `{"v":1,"id":"x","type":"deploy","time":"2026-12-01T09:00:00Z"}` + "\n" +
		strings.TrimSuffix(string(encodeLines(t, []event.Event{good})), "\n")
	got, err := decode(strings.NewReader(in))
	require.NoError(t, err)
	assert.Equal(t, []string{good.ID, good.ID}, ids(got))
}

func TestRawReadsEveryVersion1EventType(t *testing.T) {
	s := New(testPaths(t), jakarta)
	day := at(1, 12, 0)
	writeDay(t, s, day, fixtures.V1(t, "events.jsonl"))

	got, err := s.Raw(t.Context(), day)

	require.NoError(t, err)
	var types []event.Type
	for _, e := range got {
		types = append(types, e.Type)
	}
	assert.Equal(t, []event.Type{event.Commit, event.Checkout, event.Merge, event.Rewrite, event.Push,
		event.Note, event.NoteUpdated, event.NoteRemoved}, types)
}

func TestDayIgnoresUnknownFields(t *testing.T) {
	s := New(testPaths(t), jakarta)
	day := at(1, 12, 0)
	good := newNote("ok", at(1, 9, 0)).Sealed()
	line := strings.Replace(string(encodeLines(t, []event.Event{good})), `"v":1,`, `"v":1,"mood":"calm",`, 1)
	writeDay(t, s, day, []byte(line))

	got, err := s.Day(t.Context(), day)

	require.NoError(t, err)
	assert.Equal(t, []string{good.ID}, ids(got))
}

func TestDayRefusesAnEventOfANewerVersion(t *testing.T) {
	s := New(testPaths(t), jakarta)
	day := at(1, 12, 0)
	good := newNote("ok", at(1, 9, 0)).Sealed()
	newer := `{"v":2,"id":"x","type":"note","time":"2026-12-01T09:00:00Z","text":"later"}` + "\n"
	writeDay(t, s, day, append(encodeLines(t, []event.Event{good}), newer...))

	_, err := s.Day(t.Context(), day)

	require.ErrorIs(t, err, event.ErrNewerVersion)
	assert.ErrorContains(t, err, "event version 2 is newer than this devtrack reads (1); update devtrack")
}

func TestDecodeReadError(t *testing.T) {
	boom := errors.New("boom")
	_, err := decode(iotest.ErrReader(boom))
	require.ErrorIs(t, err, boom)
}

func TestFold(t *testing.T) {
	n1 := newNote("first", at(1, 10, 0)).Sealed()
	n2 := newNote("second", at(1, 9, 0)).Sealed()
	c := newCommit("abc", at(1, 9, 0)).Sealed()
	later := at(2, 8, 0)
	upd := event.Update(n1, event.Event{Kind: "meeting", Text: "edited"}, later)
	upd2 := event.Update(n1, event.Event{Kind: "work", Text: "edited again"}, later.Add(time.Minute))
	rm := event.Remove(n2, later)

	tests := []struct {
		name string
		in   []event.Event
		want []string // texts, or ids for commits, in output order
	}{
		{"empty", nil, nil},
		{"sorts by time then id", []event.Event{n1, n2, c}, sortedPair(n2, c, "first")},
		{"drops repeated ids", []event.Event{n1, n1, n1}, []string{"first"}},
		{"applies updates in file order", []event.Event{n1, upd, upd2}, []string{"edited again"}},
		{"removes notes", []event.Event{n1, n2, rm}, []string{"first"}},
		{"update after remove stays removed", []event.Event{n2, rm, event.Update(n2, n1, later)}, nil},
		{"correction before its note", []event.Event{upd, n1}, []string{"edited"}},
		{"correction without note", []event.Event{rm, upd}, nil},
		{"correction on a commit is ignored", []event.Event{c, event.Remove(c, later)}, []string{c.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, e := range fold(tt.in) {
				assert.False(t, e.Type.IsCorrection())
				if e.Type == event.Note {
					got = append(got, e.Text)
				} else {
					got = append(got, e.ID)
				}
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

// sortedPair returns n's text and c's id in id order, then last.
func sortedPair(n, c event.Event, last string) []string {
	if n.ID < c.ID {
		return []string{n.Text, c.ID, last}
	}
	return []string{c.ID, n.Text, last}
}

func TestDaysListsDaysWithFilesInRange(t *testing.T) {
	s := New(testPaths(t), jakarta)
	require.NoError(t, s.Append(t.Context(),
		newNote("a", at(1, 9, 0)), newNote("b", at(3, 9, 0)), newNote("c", at(4, 23, 0)), newNote("d", at(6, 9, 0))))
	day := filepath.Dir(s.Path(at(5, 0, 0)))
	require.NoError(t, os.MkdirAll(day, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(day, "05.remote.jsonl"), nil, 0o600))

	got, err := s.Days(t.Context(), at(3, 12, 0), at(5, 12, 0))
	require.NoError(t, err)
	assert.Equal(t, []time.Time{at(3, 0, 0), at(4, 0, 0)}, got)

	got, err = s.Days(t.Context(), time.Time{}, at(6, 0, 0))
	require.NoError(t, err)
	assert.Equal(t, []time.Time{at(1, 0, 0), at(3, 0, 0), at(4, 0, 0), at(6, 0, 0)}, got)
}

func TestDaysEmptyStore(t *testing.T) {
	got, err := New(testPaths(t), jakarta).Days(t.Context(), time.Time{}, at(6, 0, 0))
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestRawKeepsFileOrderAndCorrections(t *testing.T) {
	s := New(testPaths(t), jakarta)
	n := newNote("draft", at(1, 9, 0)).Sealed()
	c := newCommit("abc", at(1, 8, 0)).Sealed()
	rm := event.Remove(n, at(1, 10, 0)).Sealed()
	require.NoError(t, s.Append(t.Context(), n, c, n, rm))
	day := s.Path(n.Time)
	f, err := os.OpenFile(day, os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = f.WriteString("not json\n")
	require.NoError(t, errors.Join(err, f.Close()))

	got, err := s.Raw(t.Context(), n.Time)
	require.NoError(t, err)
	assert.Equal(t, []string{n.ID, c.ID, rm.ID}, ids(got))
}
