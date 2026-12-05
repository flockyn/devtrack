package cli

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
)

// pushed2025 runs daily on a day of 2025 with a note and returns the files
// it pushed.
func pushed2025(t *testing.T) []string {
	t.Helper()
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2025-12-01")
	require.NoError(t, err)
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	day := store.New(paths, jakarta).Path(time.Date(2025, 12, 1, 0, 0, 0, 0, jakarta))
	long := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(day, long, long)) // written well before the push, as on a slow machine
	_, err = run(t, "dev", "daily", "--date", "2025-12-01", "--skip-lookup")
	require.NoError(t, err)
	return []string{"logs/2025/2025_W49_Dec_01-Dec_05.md", "events/2025/12/01.generated.md", "events/2025/12/01.jsonl"}
}

func TestArchiveDryRunListsWhatWouldGoAndChangesNothing(t *testing.T) {
	remote := useLogRepo(t, "")
	files := pushed2025(t)
	head := fixtures.Git(t, remote, "rev-parse", "HEAD")

	out, err := run(t, "dev", "archive", "--year", "2025", "--dry-run")

	require.NoError(t, err)
	assert.Equal(t, "would write archive/2025.zip with:\n  "+strings.Join(files, "\n  ")+"\n"+
		"would remove from the log repo:\n  "+strings.Join(files, "\n  ")+"\n"+
		"would delete the local events of:\n  2025-12-01\n", out)
	assert.Equal(t, head, fixtures.Git(t, remote, "rev-parse", "HEAD"))
}

func TestArchiveArchivesTheYear(t *testing.T) {
	remote := useLogRepo(t, "")
	files := pushed2025(t)

	out, err := run(t, "dev", "archive", "--year", "2025")

	require.NoError(t, err)
	assert.Equal(t, "archived 2025: 3 files in archive/2025.zip\nremoved 3 files from the log repo\n"+
		"deleted the local events of 1 days\n", out)
	assert.Equal(t, "chore: archive 2025", fixtures.Git(t, remote, "log", "-1", "--format=%s"))
	tree := fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD")
	assert.Contains(t, tree, "archive/2025.zip")
	for _, f := range files {
		assert.NotContains(t, tree, f)
	}
}

func TestArchivePushesTheUnpushedDaysOfTheYearFirst(t *testing.T) {
	remote := useLogRepo(t, "")
	_, err := run(t, "dev", "add", "Review backlog", "--date", "2025-12-01")
	require.NoError(t, err)

	out, err := run(t, "dev", "archive", "--year", "2025")

	require.NoError(t, err)
	assert.Contains(t, out, "archived 2025: 1 files in archive/2025.zip\n")
	assert.Equal(t, "events/2025/12/01.jsonl", fixtures.Git(t, remote, "show", "--name-only", "--format=", "HEAD~1", "--", "events"))
}

func TestArchiveOfAnArchivedYearSaysSo(t *testing.T) {
	useLogRepo(t, "")
	pushed2025(t)
	_, err := run(t, "dev", "archive", "--year", "2025")
	require.NoError(t, err)

	out, err := run(t, "dev", "archive", "--year", "2025", "--dry-run")

	require.NoError(t, err)
	assert.Equal(t, "2025 is already archived in archive/2025.zip\n", out)
}

func TestDailyArchivesThePreviousYearOnceDue(t *testing.T) {
	remote := useLogRepo(t, "")
	pushed2025(t)
	_, err := run(t, "dev", "add", "Plan the year", "--date", "2026-01-20")
	require.NoError(t, err)

	out, err := run(t, "dev", "daily", "--date", "2026-01-20", "--skip-lookup")

	require.NoError(t, err)
	assert.Contains(t, out, "archive: 3 files of 2025 in archive/2025.zip\n")
	assert.Equal(t, "chore: archive 2025", fixtures.Git(t, remote, "log", "-1", "--format=%s"))
}

// touch2025 marks the local file of 2025-12-01 as changed after the last sync.
func touch2025(t *testing.T) string {
	t.Helper()
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	day := store.New(paths, jakarta).Path(time.Date(2025, 12, 1, 0, 0, 0, 0, jakarta))
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(day, later, later))
	return day
}

func TestDailyNeverPushesTheDaysOfAnArchivedYearAgain(t *testing.T) {
	remote := useLogRepo(t, "")
	pushed2025(t)
	local := touch2025(t)
	_, err := run(t, "dev", "daily", "--date", "2026-12-05", "--skip-lookup")
	require.NoError(t, err)
	require.Contains(t, fixtures.Git(t, remote, "log", "--format=%s"), "chore: archive 2025")
	assert.NoFileExists(t, local, "the zip holds it; local_retention is 0")
	_, err = run(t, "dev", "add", "Plan the week", "--date", "2026-12-05")
	require.NoError(t, err)

	_, err = run(t, "dev", "daily", "--date", "2026-12-05", "--skip-lookup")

	require.NoError(t, err)
	assert.NotContains(t, fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD"), "events/2025/")
}

func TestDailyRefusesADayOfAnArchivedYear(t *testing.T) {
	remote := useLogRepo(t, "")
	pushed2025(t)
	_, err := run(t, "dev", "archive", "--year", "2025")
	require.NoError(t, err)
	head := fixtures.Git(t, remote, "rev-parse", "HEAD")

	_, err = run(t, "dev", "daily", "--date", "2025-12-02", "--skip-lookup")

	assert.EqualError(t, err, "2025 is archived in archive/2025.zip; its days can no longer run")
	assert.Equal(t, head, fixtures.Git(t, remote, "rev-parse", "HEAD"))
}
