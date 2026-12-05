package logrepo

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
