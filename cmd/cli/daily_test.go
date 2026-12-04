package cli

import (
	"errors"
	"fmt"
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

// useLogRepo sets up a config whose log repo clones a new bare remote, and
// returns the remote's path.
func useLogRepo(t *testing.T) string {
	t.Helper()
	fixtures.IsolateGit(t)
	remote := filepath.Join(t.TempDir(), "log.git")
	fixtures.Git(t, t.TempDir(), "init", "-q", "--bare", remote)
	useNotes(t, "[log_repo]\npath = '"+filepath.Join(t.TempDir(), "log")+"'\nremote = '"+remote+"'\n")
	return remote
}

func TestDailyPushesTheDayToTheLogRepo(t *testing.T) {
	remote := useLogRepo(t)
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)

	out, err := run(t, "dev", "daily", "--date", "2026-12-01", "--skip-lookup")

	require.NoError(t, err)
	assert.Contains(t, fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.jsonl"), `"text":"Review backlog"`)
	assert.Regexp(t, `collect: 1 events\n`+
		`collect: done in \S+\n`+
		`lookup: note: lookup skipped on request\n`+
		`lookup: done in \S+\n`+
		`push: done in \S+\n$`, out)
}

func TestDailyExitsAtOnceWhileAnotherRuns(t *testing.T) {
	remote := useLogRepo(t)
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2026-12-01")
	require.NoError(t, err)
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(paths.State, 0o700))
	held, err := platform.Lock(t.Context(), filepath.Join(paths.State, "daily.lock"))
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
}

func TestExitCodeTellsPartialFromTotalFailure(t *testing.T) {
	assert.Equal(t, 0, exitCode(nil))
	assert.Equal(t, 1, exitCode(errors.New("push: remote rejected")))
	assert.Equal(t, 2, exitCode(fmt.Errorf("%w: lookup: 401 Unauthorized", pipeline.ErrPartial)))
}
