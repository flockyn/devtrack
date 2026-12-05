package cli

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/test/fixtures"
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
		"last_daily_run": null, "last_daily_run_outcome": null, "next_run": null}`, out)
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

var berlin = mustLoad("Europe/Berlin")

// usePushedDay sets up a config in Europe/Berlin with a log repo, records a
// note on 2026-12-01 and runs daily for that day, which pushes it.
func usePushedDay(t *testing.T) platform.Paths {
	t.Helper()
	fixtures.IsolateGit(t)
	remote := filepath.Join(t.TempDir(), "log.git")
	fixtures.Git(t, t.TempDir(), "init", "-q", "--bare", remote)
	writeConfig(t, useHome(t), "version = 1\ntimezone = \"Europe/Berlin\"\n"+
		"[log_repo]\npath = '"+filepath.Join(t.TempDir(), "log")+"'\nremote = '"+remote+"'\n")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)
	_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")
	require.NoError(t, err)
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	return paths
}

func TestStatusCountsEventsSinceTheLastPush(t *testing.T) {
	paths := usePushedDay(t)
	pushed, err := logrepo.LastPush(paths.State)
	require.NoError(t, err)

	out, err := run(t, "dev", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "Since last push:    0 (pushed "+pushed.In(berlin).Format("2006-01-02 15:04")+")\n")

	_, err = run(t, "dev", "add", "Write report")
	require.NoError(t, err)
	out, err = run(t, "dev", "status", "--json")
	require.NoError(t, err)
	assert.Contains(t, out, `"since_last_push": 1,`)
	assert.Contains(t, out, `"last_push": "`+pushed.In(berlin).Format(time.RFC3339Nano)+`"`)
}

func TestStatusShowsTheLastDailyRun(t *testing.T) {
	paths := usePushedDay(t)
	last, err := pipeline.ReadLastRun(paths.State)
	require.NoError(t, err)

	out, err := run(t, "dev", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "Last daily run:     "+last.At.In(berlin).Format("2006-01-02 15:04")+" (ok)\n")

	out, err = run(t, "dev", "status", "--json")
	require.NoError(t, err)
	assert.Contains(t, out, `"last_daily_run": "`+last.At.In(berlin).Format(time.RFC3339Nano)+`",`)
	assert.Contains(t, out, `"last_daily_run_outcome": "ok",`)
}
