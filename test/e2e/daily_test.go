package e2e_test

import (
	"path/filepath"
	"strings"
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
		Return([]host.Change{{Number: 7, Title: "Fix login", State: "merged", URL: changeURL,
			Branch: host.Branch{Remote: "git@git.example.com:acme/app.git", Name: "login"}}}, nil)
	answer := "## Tuesday - Dec_01\n\n**✅ Done**\n\n- **Fixed the login** · app · merged · [#7](" + changeURL + ") · 10:00\n" +
		"    - Fixed signing in.\n- **Reviewed the backlog** · 09:00\n"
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

func TestDailyRecordsTheUsersOwnRequestsWithTheirRole(t *testing.T) {
	fixtures.IsolateGit(t)
	dir := t.TempDir()
	remote := filepath.Join(dir, "log.git")
	fixtures.Git(t, dir, "init", "-q", "--bare", remote)
	day := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	paths := platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}
	s := store.New(paths, time.UTC)
	require.NoError(t, s.Append(t.Context(), event.Event{Type: event.Note, Time: day.Add(-8 * time.Hour), Text: "Planning"}.Sealed()))
	h := hosts.NewMockHost(t)
	h.EXPECT().Mine(mock.Anything, day).Return([]host.Change{{
		Number: 9, Title: "Rate limit", State: "opened", URL: "https://git.example.com/acme/api/-/merge_requests/9",
		Branch: host.Branch{Remote: "https://git.example.com/acme/api.git", Name: "fix/limit"}, Role: host.RoleReviewer, Approved: true,
	}}, nil)
	format, err := report.LoadFormat(report.FormatWeeklyDays, nil)
	require.NoError(t, err)
	d := &pipeline.Daily{
		Day:      day,
		Mode:     config.ModeRemote,
		Store:    s,
		Lookup:   pipeline.Lookup{Hosts: []pipeline.Target{{Name: "fake", Host: h, Mine: true}}},
		Reporter: pipeline.Reporter{Merger: report.Merger{Format: format}},
		Log:      &testLog{t},
	}
	require.NoError(t, d.UseLogRepo(logrepo.New(config.LogRepo{Path: filepath.Join(dir, "log"), Remote: remote}, s, paths.State)))

	require.NoError(t, d.Run(t.Context()))

	records := fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.changes.json")
	for _, want := range []string{`"number": 9`, `"branch": "fix/limit"`, `"role": "reviewer"`, `"approved": true`} {
		assert.Contains(t, records, want)
	}
}

func TestDailyNamesARequestAfterItsRepoAliasInBothModes(t *testing.T) {
	for _, mode := range []string{config.ModeLocal, config.ModeRemote} {
		t.Run(mode, func(t *testing.T) {
			fixtures.IsolateGit(t)
			dir := t.TempDir()
			remote := filepath.Join(dir, "log.git")
			fixtures.Git(t, dir, "init", "-q", "--bare", remote)
			day := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
			paths := platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}
			s := store.New(paths, time.UTC)
			login := host.Branch{Remote: "git@git.example.com:acme/shop.git", Name: "login"}
			require.NoError(t, s.Append(t.Context(),
				event.Event{Type: event.Push, Time: day.Add(-8 * time.Hour), Repo: "Shop", Remote: login.Remote, Branch: login.Name}.Sealed(),
			))
			h := hosts.NewMockHost(t)
			h.EXPECT().Owns(mock.Anything).Return(true)
			h.EXPECT().Changes(mock.Anything, day, mock.Anything).Return([]host.Change{
				{Number: 7, Title: "Fix login", State: "merged", URL: changeURL, Project: "Shop App", Branch: login},
			}, nil)
			format, err := report.LoadFormat(report.FormatWeeklyDays, nil)
			require.NoError(t, err)
			repoDir := filepath.Join(dir, "log")
			d := &pipeline.Daily{
				Day:    day,
				Mode:   mode,
				Store:  s,
				Lookup: pipeline.Lookup{Hosts: []pipeline.Target{{Name: "fake", Host: h}}, Aliases: map[string]string{"~/code/shop": "Shop"}},
				Reporter: pipeline.Reporter{
					Merger: report.Merger{Format: format}, Dir: repoDir, Filename: report.WeeklyDaysFilename,
				},
				Log: &testLog{t},
			}
			require.NoError(t, d.UseLogRepo(logrepo.New(config.LogRepo{Path: repoDir, Remote: remote}, s, paths.State)))

			require.NoError(t, d.Run(t.Context()))

			assert.Contains(t, fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.changes.json"), `"project": "Shop"`)
			if mode == config.ModeLocal {
				assert.Contains(t, fixtures.Git(t, remote, "show", "HEAD:logs/2026/2026_W49_Nov_30-Dec_04.md"),
					"- **Fix login** · Shop · merged · [#7]("+changeURL+") · 10:00\n")
			}
		})
	}
}

// testLog writes the run's log lines to the test log.
type testLog struct{ t *testing.T }

func (l *testLog) Write(p []byte) (int, error) {
	l.t.Log(string(p))
	return len(p), nil
}

func TestTheBinaryRecordsTheDayAndDailyReportsIt(t *testing.T) {
	u := newUser(t)
	gitlab := fixtures.NewGitLabHost(t)
	tg := fixtures.NewTelegram(t, "123456:test-token")
	remote := filepath.Join(t.TempDir(), "log.git")
	fixtures.Git(t, t.TempDir(), "init", "-q", "--bare", remote)
	u.configure("[log_repo]\npath = '" + filepath.Join(u.home, "log") + "'\nremote = '" + remote + "'\n" +
		"[[hosts]]\ntype = 'gitlab'\nurl = '" + gitlab.URL + "'\ntoken = 'test-token'\n" +
		"[llm]\nprovider = 'openai'\napi_key = 'test-key'\nbase_url = '" + fixtures.NewChatModel(t) + "'\n" +
		"[[outputs]]\ntype = 'telegram'\ntoken = '123456:test-token'\nchat_id = 42\nbase_url = '" + tg.URL + "'\n")
	u.run(u.root, "install")
	repo := u.work(gitlab.Repo(t, "group/sub/app"), "fix/typo", "Fix typo in README")
	u.run(repo, "add", "Review backlog")

	u.run(repo, "daily")

	files := fixtures.Git(t, remote, "show", "--name-only", "--format=%s", "HEAD")
	assert.Contains(t, files, "docs: ")
	var log, changes string
	for _, f := range strings.Fields(files) {
		switch {
		case strings.HasPrefix(f, "logs/"):
			log = fixtures.Git(t, remote, "show", "HEAD:"+f)
		case strings.HasSuffix(f, ".changes.json"):
			changes = fixtures.Git(t, remote, "show", "HEAD:"+f)
		}
	}
	assert.Contains(t, changes, `"number": 11`)
	for _, want := range []string{"Review backlog", "Fix typo in README", mergedURL, fixtures.ModelLine} {
		assert.Contains(t, log, want)
	}
	sent := tg.Sent()
	require.Len(t, sent, 1)
	assert.Equal(t, int64(42), sent[0].ChatID)
	assert.Contains(t, sent[0].Text, "Review backlog")
	assert.Contains(t, sent[0].Text, "Summarised by the model")
}

const mergedURL = "https://gitlab.example.com/group/sub/app/-/merge_requests/11"
