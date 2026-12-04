package cli

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
