package gitrepo_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/internal/plugin/output/gitrepo"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
)

var day = time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)

// written returns a log repo with the day's note written but not committed,
// and the path of its bare remote.
func written(t *testing.T) (*logrepo.Repo, string) {
	t.Helper()
	fixtures.IsolateGit(t)
	dir := t.TempDir()
	remote := filepath.Join(dir, "log.git")
	fixtures.Git(t, dir, "init", "-q", "--bare", remote)
	s := store.New(platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}, time.UTC)
	require.NoError(t, s.Append(t.Context(), event.Event{Type: event.Note, Time: day, Kind: "work", Text: "standup"}.Sealed()))
	repo := logrepo.New(config.LogRepo{Path: filepath.Join(dir, "log"), Remote: remote}, s, filepath.Join(dir, "state"))
	require.NoError(t, repo.Write(t.Context(), day))
	return repo, remote
}

func TestPublishCommitsTheReportWithTheEvents(t *testing.T) {
	repo, remote := written(t)

	err := gitrepo.New(repo).Publish(t.Context(), output.Report{Day: day, Path: "logs/2026/2026-12-01.md", Content: []byte("# Log\n")})

	require.NoError(t, err)
	assert.Equal(t, "docs: 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"))
	assert.Equal(t, "events/2026/12/01.jsonl\nlogs/2026/2026-12-01.md", fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD"))
}

func TestPublishCommitsTheGeneratedLinesWithTheReport(t *testing.T) {
	repo, remote := written(t)

	err := gitrepo.New(repo).Publish(t.Context(), output.Report{
		Day: day, Path: "logs/2026/2026-12-01.md", Content: []byte("# Log\n"),
		Generated: []byte("## Tuesday\n"), GeneratedPath: "events/2026/12/01.generated.md",
	})

	require.NoError(t, err)
	assert.Equal(t, "## Tuesday", fixtures.Git(t, remote, "show", "HEAD:events/2026/12/01.generated.md"))
}

func TestPublishWithoutAReportCommitsTheEvents(t *testing.T) {
	repo, remote := written(t)

	require.NoError(t, gitrepo.New(repo).Publish(t.Context(), output.Report{Day: day}))

	assert.Equal(t, "chore: events through 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"))
}
