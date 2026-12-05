package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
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
