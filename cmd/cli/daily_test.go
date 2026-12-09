package cli

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/webhook"
	"github.com/flockyn/devtrack/test/fixtures"
)

// useLogRepo sets up a config, with extra appended, whose log repo clones a
// new bare remote, and returns the remote's path.
func useLogRepo(t *testing.T, extra string) string {
	t.Helper()
	fixtures.IsolateGit(t)
	remote := filepath.Join(t.TempDir(), "log.git")
	fixtures.Git(t, t.TempDir(), "init", "-q", "--bare", remote)
	useNotes(t, "[log_repo]\npath = '"+filepath.Join(t.TempDir(), "log")+"'\nremote = '"+remote+"'\n"+extra)
	return remote
}

func TestDailyPushesTheDayToTheLogRepo(t *testing.T) {
	remote := useLogRepo(t, "")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)

	out, err := run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")

	require.NoError(t, err)
	assert.Contains(t, fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.jsonl"), `"text":"Review backlog"`)
	assert.Contains(t, out, "lookup: note: lookup skipped on request\n")
}

func TestDailySkipLookupIgnoresHostsThatCannotBeBuilt(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_UNSET_TOKEN", "")
	remote := useLogRepo(t, "[[hosts]]\ntype = 'github'\ntoken = 'env:DEVTRACK_TEST_UNSET_TOKEN'\n")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)

	_, err = run(t, "dev", "daily", "--date", "2026-12-01")
	require.ErrorContains(t, err, "DEVTRACK_TEST_UNSET_TOKEN is not set")

	out, err := run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")
	require.NoError(t, err)
	assert.Contains(t, fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.jsonl"), `"text":"Review backlog"`)
	assert.Contains(t, out, "lookup: note: lookup skipped on request\n")
}

func TestDailyExitsAtOnceWhileAnotherRuns(t *testing.T) {
	remote := useLogRepo(t, "")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(paths.State, 0o700))
	held, err := platform.Lock(t.Context(), filepath.Join(paths.State, pipeline.LockFileName))
	require.NoError(t, err)
	defer func() { _ = held.Close() }()

	done := make(chan error, 1)
	go func() {
		_, err := run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")
		done <- err
	}()
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("daily waited for the run holding the lock")
	}

	assert.EqualError(t, err, "another daily run is in progress")
	assert.Empty(t, fixtures.Git(t, remote, "branch", "--list"), "nothing pushed")
	last, err := pipeline.ReadLastRun(paths.State)
	require.NoError(t, err)
	assert.Equal(t, pipeline.LastRun{}, last, "a refused run records nothing")
}

func TestDailyRecordsHowTheRunEnded(t *testing.T) {
	t.Setenv("DEVTRACK_TEST_UNSET_TOKEN", "")
	useLogRepo(t, "[[hosts]]\ntype = 'github'\ntoken = 'env:DEVTRACK_TEST_UNSET_TOKEN'\n")
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	before := time.Now()

	_, err = run(t, "dev", "daily", "--date", "2026-12-01")
	require.Error(t, err)
	last, err := pipeline.ReadLastRun(paths.State)
	require.NoError(t, err)
	assert.Equal(t, "failed", last.Outcome)
	assert.False(t, last.At.Before(before), "the run started at %v, before %v", last.At, before)

	_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")
	require.NoError(t, err)
	last, err = pipeline.ReadLastRun(paths.State)
	require.NoError(t, err)
	assert.Equal(t, "ok", last.Outcome)
}

func TestDailyRecordsTheDayItReportedWhenItReadItsEvents(t *testing.T) {
	useLogRepo(t, "")
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)

	_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")

	require.NoError(t, err)
	last, err := pipeline.ReadLastRun(paths.State)
	require.NoError(t, err)
	got, err := pipeline.ReadReported(paths.State)
	require.NoError(t, err)
	assert.Equal(t, []string{"2026-12-01"}, slices.Collect(maps.Keys(got)))
	// Both times can fall on the same clock tick, so equal counts as after.
	assert.False(t, got["2026-12-01"].Before(last.At), "reported at %v, before the run's start %v", got["2026-12-01"], last.At)
	assert.False(t, got["2026-12-01"].After(time.Now()))
}

func TestDailyCommitsTheEventsTheSettingsAndTheReportInOneCommit(t *testing.T) {
	remote := useLogRepo(t, "")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)

	_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")

	require.NoError(t, err)
	assert.Equal(t, "docs: 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"))
	assert.Equal(t, ".devtrack/prompt.md\n"+
		".devtrack/report.toml\n"+
		".devtrack/weekly-days/day.md.tmpl\n"+
		".devtrack/weekly-days/file.md.tmpl\n"+
		"events/2026/12/01.generated.md\n"+
		"events/2026/12/01.jsonl\n"+
		"logs/2026/2026_W49_Nov_30-Dec_04.md", fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD"))
	assert.Regexp(t, `## Tuesday - Dec_01\n\n\*\*✅ Done\*\*\n\n- \*\*Review backlog\*\* · \d{2}:\d{2}\n`,
		fixtures.Git(t, remote, "show", "HEAD:logs/2026/2026_W49_Nov_30-Dec_04.md"))
}

func TestDailyCommitsTheReportOfADayChangedAfterItsRunWithTheNextRun(t *testing.T) {
	remote := useLogRepo(t, "")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)
	_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")
	require.NoError(t, err)
	_, err = run(t, "dev", "add", "Hotfix login", "--date", "2026-12-01")
	require.NoError(t, err)

	out, err := run(t, "dev", "daily", "--date", "2026-12-02", "--skip-lookup")

	require.NoError(t, err)
	assert.Contains(t, out, "catch-up: 2026-12-01 changed after its report; rebuilding it\n")
	assert.Equal(t, "docs: 2026-12-01\ndocs: 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"))
	tuesday := section(t, remote, "## Tuesday - Dec_01\n")
	assert.Regexp(t, `- \*\*Review backlog\*\* · \d{2}:\d{2}\n`, tuesday)
	assert.Regexp(t, `- \*\*Hotfix login\*\* · \d{2}:\d{2}\n`, tuesday, "entries added in the same second come in either order")
}

// settle makes the events file of the YYYY-MM-DD day look written an hour
// ago, so the next run does not see it as changed after its report.
func settle(t *testing.T, day string) {
	t.Helper()
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	before := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(paths.Data, "events", day[:4], day[5:7], day[8:]+".jsonl"), before, before))
}

// setReported records in the state dir that day was reported at.
func setReported(t *testing.T, state, day string, at time.Time) {
	t.Helper()
	b, err := json.Marshal(map[string]time.Time{day: at})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(state, "daily.reported"), b, 0o600))
}

func TestDailyCommitsTheReportOfADayChangedAfterItsRunButPushedBeforeTheNextOne(t *testing.T) {
	remote := useLogRepo(t, "")
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	_, err = run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)
	_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")
	require.NoError(t, err)
	// A note added while the next day's run waits, after its catch-up and before its push.
	_, err = run(t, "dev", "add", "Hotfix login", "--date", "2026-12-01")
	require.NoError(t, err)
	setReported(t, paths.State, "2026-12-01", time.Now().Add(time.Minute))
	_, err = run(t, "dev", "daily", "--date", "2026-12-02", "--skip-lookup")
	require.NoError(t, err)
	require.Contains(t, fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.jsonl"), "Hotfix login", "pushed by the next run")
	added := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(paths.Data, "events", "2026", "12", "01.jsonl"), added, added))
	setReported(t, paths.State, "2026-12-01", added.Add(-time.Hour))

	out, err := run(t, "dev", "daily", "--date", "2026-12-03", "--skip-lookup")

	require.NoError(t, err)
	assert.Contains(t, out, "catch-up: 2026-12-01 changed after its report; rebuilding it\n")
	assert.Equal(t, "2", fixtures.Git(t, remote, "rev-list", "--count", "--grep=docs: 2026-12-01", "HEAD"))
	assert.Regexp(t, `- \*\*Hotfix login\*\* · \d{2}:\d{2}\n`, section(t, remote, "## Tuesday - Dec_01\n"))
}

// section returns the part of the W49 report on the remote's HEAD from
// heading up to the next day's heading.
func section(t *testing.T, remote, heading string) string {
	t.Helper()
	report := fixtures.Git(t, remote, "show", "HEAD:logs/2026/2026_W49_Nov_30-Dec_04.md")
	_, after, found := strings.Cut(report, heading)
	require.True(t, found, "no %q in the report", heading)
	day, _, _ := strings.Cut(after, "\n## ")
	return day
}

func TestDailyInRemoteModeCallsTheWebhookForADayChangedAfterItsRun(t *testing.T) {
	n := fixtures.NewN8n(t, webhook.SignatureHeader, func(b []byte) string { return webhook.Sign("secret", b) })
	useLogRepo(t, "[pipeline]\nmode = 'remote'\n[pipeline.remote]\nwebhook = '"+n.Webhook()+"'\nsecret = 'secret'\n")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)
	_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")
	require.NoError(t, err)
	_, err = run(t, "dev", "add", "Hotfix login", "--date", "2026-12-01")
	require.NoError(t, err)

	_, err = run(t, "dev", "daily", "--date", "2026-12-02", "--skip-lookup")

	require.NoError(t, err)
	require.Len(t, n.Received(), 3)
	assert.Contains(t, string(n.Received()[1]), `"day":"2026-12-01","events":2`)
	assert.Contains(t, string(n.Received()[2]), `"day":"2026-12-02","events":0`)
}

func TestDailyInRemoteModeCommitsTheEventsAndTheSettingsThenCallsTheWebhook(t *testing.T) {
	n := fixtures.NewN8n(t, webhook.SignatureHeader, func(b []byte) string { return webhook.Sign("secret", b) })
	remote := useLogRepo(t, "[pipeline]\nmode = 'remote'\n[pipeline.remote]\nwebhook = '"+n.Webhook()+"'\nsecret = 'secret'\n")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)

	_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")

	require.NoError(t, err)
	assert.Equal(t, "chore: events through 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"))
	assert.Contains(t, fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD"), ".devtrack/report.toml")
	require.Len(t, n.Received(), 1)
	assert.Contains(t, string(n.Received()[0]), `"day":"2026-12-01"`)
}

func TestDailyInRemoteModeCallsTheWebhookOnlyWithTheWebhookTrigger(t *testing.T) {
	for trigger, calls := range map[string]int{"": 1, "trigger = 'webhook'\n": 1, "trigger = 'push'\n": 0} {
		t.Run(trigger, func(t *testing.T) {
			n := fixtures.NewN8n(t, webhook.SignatureHeader, func(b []byte) string { return webhook.Sign("secret", b) })
			remote := useLogRepo(t, "[pipeline]\nmode = 'remote'\n[pipeline.remote]\nwebhook = '"+n.Webhook()+"'\nsecret = 'secret'\n"+trigger)
			_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
			require.NoError(t, err)

			_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")

			require.NoError(t, err)
			assert.Equal(t, "chore: events through 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"), "pushed")
			assert.Len(t, n.Received(), calls)
		})
	}
}

func TestDailySendsTheDaysSectionToTelegram(t *testing.T) {
	tg := fixtures.NewTelegram(t, "123456:test-token")
	useLogRepo(t, "[[outputs]]\ntype = 'telegram'\ntoken = '123456:test-token'\nchat_id = 42\nbase_url = '"+tg.URL+"'\n")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)

	_, err = run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")

	require.NoError(t, err)
	sent := tg.Sent()
	require.Len(t, sent, 1)
	assert.Equal(t, int64(42), sent[0].ChatID)
	assert.Contains(t, sent[0].Text, "Review backlog")
}

func TestDailyUpdatesTheWeeksFileInGoogleDrive(t *testing.T) {
	f := useGDrive(t)
	useLogRepo(t, strings.Replace(gdriveConfig, "version = 1\n", "", 1)+"folder = 'Activity/{{.ISOYear}}'\nformat = 'md'\n")
	_, err := run(t, "dev", "auth", "gdrive")
	require.NoError(t, err)

	for _, day := range []string{"2026-12-01", "2026-12-02"} {
		_, err = run(t, "dev", "add", "Review backlog on "+day, "--date", day)
		require.NoError(t, err)
		settle(t, day)
		_, err = run(t, "dev", "daily", "--date", day, "--skip-lookup")
		require.NoError(t, err)
	}

	files := f.Files()
	require.Len(t, files, 3, "two folders and one week file")
	assert.Equal(t, "2026_W49_Nov_30-Dec_04.md", files[2].Name)
	assert.Equal(t, 1, files[2].Updates)
	assert.Contains(t, string(files[2].Content), "Review backlog on 2026-12-02")
}
