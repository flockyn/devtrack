package logrepo

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

func TestPullClonesThenBringsInOtherMachinesCommits(t *testing.T) {
	remote := newRemote(t)
	other, m := newMachine(t, remote), newMachine(t, remote)
	require.NoError(t, other.store.Append(t.Context(), note("a", at(1, 9))))
	require.NoError(t, other.repo.Sync(t.Context(), at(1, 18)))

	require.NoError(t, m.repo.Pull(t.Context()))
	assert.FileExists(t, filepath.Join(m.cfg.Path, "events", "2026", "12", "01.jsonl"))

	require.NoError(t, other.store.Append(t.Context(), note("b", at(2, 9))))
	require.NoError(t, other.repo.Sync(t.Context(), at(2, 18)))
	require.NoError(t, m.repo.Pull(t.Context()))
	assert.FileExists(t, filepath.Join(m.cfg.Path, "events", "2026", "12", "02.jsonl"))
}

func TestPublishCommitsTheChangesUnderThePathsAndPushes(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	require.NoError(t, m.repo.Pull(t.Context()))
	require.NoError(t, os.RemoveAll(filepath.Join(m.cfg.Path, "events")))
	require.NoError(t, writeFile(m.cfg.Path, "archive/2026.zip", []byte("zip")))
	require.NoError(t, writeFile(m.cfg.Path, "notes.md", []byte("left alone")))

	require.NoError(t, m.repo.Publish(t.Context(), "chore: archive 2026", "archive", "events"))

	assert.Equal(t, "chore: archive 2026", fixtures.Git(t, remote, "log", "-1", "--format=%s"))
	assert.Equal(t, "archive/2026.zip", fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD"))
	assert.Equal(t, "?? notes.md", fixtures.Git(t, m.cfg.Path, "status", "--porcelain"))
}
