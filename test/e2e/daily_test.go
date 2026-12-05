package e2e_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
	hosts "github.com/flockyn/devtrack/test/mocks/host"
	llms "github.com/flockyn/devtrack/test/mocks/llm"
)

const changeURL = "https://git.example.com/acme/app/-/merge_requests/7"

func TestDailyCommitsTheEventsAndTheReportOnce(t *testing.T) {
	fixtures.IsolateGit(t)
	dir := t.TempDir()
	remote := filepath.Join(dir, "log.git")
	fixtures.Git(t, dir, "init", "-q", "--bare", remote)
	day := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	paths := platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}
	s := store.New(paths, time.UTC)
	require.NoError(t, s.Append(t.Context(),
		event.Event{Type: event.Push, Time: day.Add(-8 * time.Hour), Repo: "app", Remote: "git@git.example.com:acme/app.git", Branch: "login"}.Sealed(),
		event.Event{Type: event.Note, Time: day.Add(-9 * time.Hour), Kind: "work", Text: "Review backlog"}.Sealed(),
	))

	h := hosts.NewMockHost(t)
	h.EXPECT().Owns(mock.Anything).Return(true)
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).
		Return([]host.Change{{Number: 7, Title: "Fix login", State: "merged", URL: changeURL}}, nil)
	answer := "## Tuesday - Dec_01\n\n- Reviewed the backlog\n- Fixed the login\n    - [app#7](" + changeURL + ") merged\n"
	model := llms.NewMockLLM(t)
	model.EXPECT().Complete(mock.Anything, "Merge it.", mock.Anything).Return(answer, nil)
	format, err := report.LoadFormat(report.FormatWeeklyDays, nil)
	require.NoError(t, err)
	repoDir := filepath.Join(dir, "log")

	d := &pipeline.Daily{
		Day:    day,
		Mode:   config.ModeLocal,
		Store:  s,
		Lookup: pipeline.Lookup{Hosts: []pipeline.Target{{Name: "fake", Host: h}}},
		Reporter: pipeline.Reporter{
			Merger:   report.Merger{Format: format, LLM: model, Prompt: "Merge it."},
			Dir:      repoDir,
			Filename: report.WeeklyDaysFilename,
		},
		Log: &testLog{t},
	}
	require.NoError(t, d.UseLogRepo(logrepo.New(config.LogRepo{Path: repoDir, Remote: remote}, s, paths.State)))

	require.NoError(t, d.Run(t.Context()))

	assert.Equal(t, "docs: 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"), "one commit")
	assert.Equal(t, ".devtrack/prompt.md\n"+
		".devtrack/report.toml\n"+
		".devtrack/weekly-days/day.md.tmpl\n"+
		".devtrack/weekly-days/file.md.tmpl\n"+
		"events/2026/12/01.changes.json\n"+
		"events/2026/12/01.generated.md\n"+
		"events/2026/12/01.jsonl\n"+
		"logs/2026/2026_W49_Nov_30-Dec_04.md", fixtures.Git(t, remote, "show", "--name-only", "--format=", "HEAD"))
	assert.Contains(t, fixtures.Git(t, remote, "show", "HEAD:logs/2026/2026_W49_Nov_30-Dec_04.md"), answer)
	assert.Contains(t, fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.jsonl"), `"text":"Review backlog"`)
	assert.Equal(t, "Merge it.", fixtures.Git(t, remote, "show", "HEAD:.devtrack/prompt.md"))
}

func TestDailyPushesTheChangeRecordsAndUpdatesThemOnTheNextRun(t *testing.T) {
	fixtures.IsolateGit(t)
	dir := t.TempDir()
	remote := filepath.Join(dir, "log.git")
	fixtures.Git(t, dir, "init", "-q", "--bare", remote)
	day := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	paths := platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}
	s := store.New(paths, time.UTC)
	login := host.Branch{Remote: "git@git.example.com:acme/app.git", Name: "login"}
	require.NoError(t, s.Append(t.Context(),
		event.Event{Type: event.Push, Time: day.Add(-8 * time.Hour), Repo: "app", Remote: login.Remote, Branch: login.Name}.Sealed(),
	))
	h := hosts.NewMockHost(t)
	h.EXPECT().Owns(mock.Anything).Return(true)
	change := host.Change{Number: 7, Title: "Fix login", State: "opened", URL: changeURL, Pipeline: "running", Branch: login}
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{change}, nil).Once()
	merged := change
	merged.State, merged.Pipeline = "merged", "success"
	h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{merged}, nil).Once()
	format, err := report.LoadFormat(report.FormatWeeklyDays, nil)
	require.NoError(t, err)
	run := func() {
		d := &pipeline.Daily{
			Day:      day,
			Mode:     config.ModeRemote,
			Store:    s,
			Lookup:   pipeline.Lookup{Hosts: []pipeline.Target{{Name: "fake", Host: h}}},
			Reporter: pipeline.Reporter{Merger: report.Merger{Format: format}},
			Log:      &testLog{t},
		}
		require.NoError(t, d.UseLogRepo(logrepo.New(config.LogRepo{Path: filepath.Join(dir, "log"), Remote: remote}, s, paths.State)))
		require.NoError(t, d.Run(t.Context()))
	}
	records := func() string { return fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.changes.json") }

	run()
	first := records()
	run()

	for _, want := range []string{`"repo": "app"`, `"remote": "git@git.example.com:acme/app.git"`, `"branch": "login"`, `"number": 7`, `"title": "Fix login"`, `"url": "` + changeURL + `"`} {
		assert.Contains(t, first, want)
	}
	assert.Contains(t, first, `"state": "opened"`)
	assert.Contains(t, records(), `"state": "merged"`)
	assert.Contains(t, records(), `"pipeline": "success"`)
	assert.NotContains(t, records(), `"opened"`, "replaced, not appended")
}

// testLog writes the run's log lines to the test log.
type testLog struct{ t *testing.T }

func (l *testLog) Write(p []byte) (int, error) {
	l.t.Log(string(p))
	return len(p), nil
}
