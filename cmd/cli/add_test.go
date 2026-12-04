package cli

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
)

var jakarta = mustLoad("Asia/Jakarta")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// useNotes points DEVTRACK_HOME at a temporary directory with a config in
// Asia/Jakarta plus extra, and returns a store reading the same files.
func useNotes(t *testing.T, extra string) *store.Store {
	t.Helper()
	path := useHome(t)
	writeConfig(t, path, "version = 1\ntimezone = \"Asia/Jakarta\"\n"+extra)
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	return store.New(paths, jakarta)
}

func day(t *testing.T, s *store.Store, date string) []event.Event {
	t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, date, jakarta)
	require.NoError(t, err)
	evs, err := s.Day(context.Background(), d.Add(12*time.Hour))
	require.NoError(t, err)
	return evs
}

func TestAddText(t *testing.T) {
	s := useNotes(t, "")
	out, err := run(t, "dev", "add", "@ Sprint planning 10:00-11:30 #shop", "--date", "2026-12-01")
	require.NoError(t, err)

	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	e := evs[0]
	assert.Equal(t, event.Note, e.Type)
	assert.Equal(t, "meeting", e.Kind)
	assert.Equal(t, "Sprint planning", e.Text)
	assert.Equal(t, "10:00", e.TimeFrom)
	assert.Equal(t, "11:30", e.TimeTo)
	assert.Equal(t, "shop", e.Project)
	assert.True(t, time.Date(2026, 12, 1, 10, 0, 0, 0, jakarta).Equal(e.Time))
	assert.Equal(t, "Added "+e.ID[:8]+"  10:00-11:30  meeting  Sprint planning #shop\n", out)
}

func TestAddJoinsArguments(t *testing.T) {
	s := useNotes(t, "")
	_, err := run(t, "dev", "add", "Support", "QA", "--date", "2026-12-01")
	require.NoError(t, err)
	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	assert.Equal(t, "work", evs[0].Kind)
	assert.Equal(t, "Support QA", evs[0].Text)
}

func TestAddFlagsWin(t *testing.T) {
	s := useNotes(t, "")
	_, err := run(t, "dev", "add", "@ Waiting for access 10:00-11:00 #shop",
		"--kind", "blocker", "--time", "09:00-18:00", "--project", "api", "--date", "2026-12-01")
	require.NoError(t, err)
	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	assert.Equal(t, "blocker", evs[0].Kind)
	assert.Equal(t, "Waiting for access", evs[0].Text)
	assert.Equal(t, []string{"09:00", "18:00", "api"}, []string{evs[0].TimeFrom, evs[0].TimeTo, evs[0].Project})
}

func TestAddDefaultsToToday(t *testing.T) {
	s := useNotes(t, "")
	_, err := run(t, "dev", "add", "> Deploy to staging")
	require.NoError(t, err)
	evs := day(t, s, time.Now().In(jakarta).Format(time.DateOnly))
	require.Len(t, evs, 1)
	assert.Equal(t, "next", evs[0].Kind)
}

func TestAddRedactsText(t *testing.T) {
	s := useNotes(t, "[collect.redaction]\nenabled = true\npatterns = ['(?i)customer-\\d+']\n")
	out, err := run(t, "dev", "add", "Call Customer-42 about invoices", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.NotContains(t, out, "Customer-42")
	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	assert.Equal(t, "Call [REDACTED] about invoices", evs[0].Text)
}

func TestAddKeepsTextWhenRedactionDisabled(t *testing.T) {
	s := useNotes(t, "[collect.redaction]\nenabled = false\npatterns = ['(?i)customer-\\d+']\n")
	_, err := run(t, "dev", "add", "Call customer-42", "--date", "2026-12-01")
	require.NoError(t, err)
	assert.Equal(t, "Call customer-42", day(t, s, "2026-12-01")[0].Text)
}

func TestAddRejectsMissingConfigFlagFile(t *testing.T) {
	useHome(t)
	missing := filepath.Join(t.TempDir(), "nope.toml")
	_, err := run(t, "dev", "add", "x", "--config", missing)
	assert.EqualError(t, err, "no config file at "+missing)
}

func TestAddRejectsInvalidConfig(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, "version = 1\ntimezone = \"Nowhere/Land\"\n")
	_, err := run(t, "dev", "add", "x")
	assert.ErrorContains(t, err, "unknown time zone")
}

func TestAddErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"invalid time in text", []string{"Call 25:00-26:00"}, `invalid time range "25:00-26:00"`},
		{"no text", []string{"@ 10:00-11:00"}, "entry has no text"},
		{"unknown kind", []string{"x", "--kind", "chore"}, `--kind: unknown kind "chore"`},
		{"invalid time flag", []string{"x", "--time", "18:00-09:00"}, "--time: invalid time range"},
		{"invalid date", []string{"x", "--date", "01/12/2026"}, `invalid date "01/12/2026": use YYYY-MM-DD`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := useNotes(t, "")
			_, err := run(t, "dev", append([]string{"add"}, tt.args...)...)
			assert.ErrorContains(t, err, tt.want)
			found, ferr := s.Find(context.Background(), "")
			require.NoError(t, ferr)
			assert.Empty(t, found, "nothing is written")
		})
	}
}

func TestDayTime(t *testing.T) {
	now, err := dayTime("", jakarta)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), now, 2*time.Second)
	assert.Equal(t, jakarta, now.Location())

	got, err := dayTime("2026-02-28", jakarta)
	require.NoError(t, err)
	assert.Equal(t, "2026-02-28", got.Format(time.DateOnly))
	assert.Equal(t, jakarta, got.Location())

	_, err = dayTime("2026-02-30", jakarta)
	assert.EqualError(t, err, `invalid date "2026-02-30": use YYYY-MM-DD`)
}
