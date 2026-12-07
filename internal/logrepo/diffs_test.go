package logrepo

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
)

// commitOf returns a commit event of repo with sha at t.
func commitOf(sha string, day, hour int) event.Event {
	return event.Event{Type: event.Commit, Time: at(day, hour), Repo: "api", SHA: sha, Subject: "Change", Branch: "main"}.Sealed()
}

// diffOf returns the record of the commit sha, with why it was taken.
func diffOf(sha string) diffs.Record {
	return diffs.Record{V: 1, Repo: "api", SHA: sha[:7], Mode: "stats", Body: "Body of " + sha[:7],
		Files: []diffs.File{{Path: "a.go", Add: 1}}, Why: "diffs.mode"}
}

func TestSyncPushesTheDiffsFileWithoutWhy(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), commitOf("aaaaaaaaaa", 1, 9), commitOf("bbbbbbbbbb", 1, 10)))
	require.NoError(t, m.store.AppendDiffs(t.Context(), at(1, 9), diffOf("aaaaaaaaaa"), diffOf("bbbbbbbbbb")))

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	assert.Equal(t,
		`{"v":1,"repo":"api","sha":"aaaaaaa","mode":"stats","body":"Body of aaaaaaa","files":[{"path":"a.go","add":1,"del":0}]}`+"\n"+
			`{"v":1,"repo":"api","sha":"bbbbbbb","mode":"stats","body":"Body of bbbbbbb","files":[{"path":"a.go","add":1,"del":0}]}`,
		remoteFile(t, remote, "events/2026/12/01.diffs.jsonl"))
}

func TestSyncAppendsOnlyTheRecordsTheRepoLacks(t *testing.T) {
	remote := newRemote(t)
	other, m := newMachine(t, remote), newMachine(t, remote)
	require.NoError(t, other.store.Append(t.Context(), commitOf("cccccccccc", 1, 8)))
	require.NoError(t, other.store.AppendDiffs(t.Context(), at(1, 8), diffOf("cccccccccc")))
	require.NoError(t, other.repo.Sync(t.Context(), at(1, 18)))
	require.NoError(t, m.store.Append(t.Context(), commitOf("aaaaaaaaaa", 1, 9)))
	require.NoError(t, m.store.AppendDiffs(t.Context(), at(1, 9), diffOf("aaaaaaaaaa")))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	require.NoError(t, m.store.Append(t.Context(), commitOf("bbbbbbbbbb", 1, 10)))
	require.NoError(t, m.store.AppendDiffs(t.Context(), at(1, 10), diffOf("bbbbbbbbbb")))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	rs, err := diffs.Decode([]byte(remoteFile(t, remote, "events/2026/12/01.diffs.jsonl")))
	require.NoError(t, err)
	var shas []string
	for _, r := range rs {
		shas = append(shas, r.SHA)
	}
	assert.Equal(t, []string{"ccccccc", "aaaaaaa", "bbbbbbb"}, shas)
}

func TestSyncCatchesUpTheDiffsOfAMissedDay(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), commitOf("aaaaaaaaaa", 1, 9)))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	offline := remote + ".offline"
	require.NoError(t, os.Rename(remote, offline))
	require.NoError(t, m.store.Append(t.Context(), commitOf("bbbbbbbbbb", 2, 9)))
	require.NoError(t, m.store.AppendDiffs(t.Context(), at(2, 9), diffOf("bbbbbbbbbb")))
	require.Error(t, m.repo.Sync(t.Context(), at(2, 18)))
	require.NoError(t, os.Rename(offline, remote))
	require.NoError(t, m.store.Append(t.Context(), commitOf("cccccccccc", 3, 9)))

	require.NoError(t, m.repo.Sync(t.Context(), at(3, 18)))

	assert.Contains(t, remoteFile(t, remote, "events/2026/12/02.diffs.jsonl"), `"sha":"bbbbbbb"`)
}
