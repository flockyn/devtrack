package logrepo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/test/fixtures"
)

const (
	appRemote = "git@gitlab.example.com:team/app.git"
	webRemote = "https://github.example.com/team/web.git"
)

var (
	login  = host.Branch{Remote: appRemote, Name: "feature/login"}
	header = host.Branch{Remote: webRemote, Name: "fix/header"}
)

func loginChange(state string) Change {
	return Change{
		Repo: "app", Remote: appRemote, Branch: "feature/login", Number: 12, Title: "Add login form",
		State: state, URL: "https://gitlab.example.com/team/app/-/merge_requests/12", Pipeline: "success",
	}
}

func headerChange() Change {
	return Change{
		Repo: "web", Remote: webRemote, Branch: "fix/header", Number: 7, Title: "Fix the header",
		State: "open", URL: "https://github.example.com/team/web/pull/7",
	}
}

func TestSyncPushesTheDayChangeRecords(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	m.repo.Changes = &Changes{
		Day: at(1, 18), Looked: []host.Branch{login, header},
		Records: []Change{loginChange("merged"), headerChange()},
	}

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	fixtures.AssertEvents(t, "changes.golden.json", []byte(remoteFile(t, remote, "events/2026/12/01.changes.json")+"\n"))
}

// pushedChanges returns the change records of the 1st on the remote.
func pushedChanges(t *testing.T, remote string) []Change {
	t.Helper()
	var f changesFile
	require.NoError(t, json.Unmarshal([]byte(remoteFile(t, remote, "events/2026/12/01.changes.json")), &f))
	return f.Changes
}

func TestSyncReplacesTheRecordsOfTheBranchesLookedUpAgain(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	m.repo.Changes = &Changes{
		Day: at(1, 18), Looked: []host.Branch{login, header},
		Records: []Change{loginChange("opened"), headerChange()},
	}
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	again := New(m.cfg, m.store, m.state)
	again.Changes = &Changes{Day: at(1, 19), Looked: []host.Branch{login}, Records: []Change{loginChange("merged")}}

	require.NoError(t, again.Sync(t.Context(), at(1, 19)))

	assert.Equal(t, []Change{headerChange(), loginChange("merged")}, pushedChanges(t, remote))
}

func TestSyncWritesNoRecordsWhenNoBranchWasLookedUp(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	m.repo.Changes = &Changes{Day: at(1, 18)}

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	assert.NotContains(t, fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD"), "01.changes.json")
}

// changesAt writes b as a change records file and returns its path.
func changesAt(t *testing.T, b []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "01.changes.json")
	require.NoError(t, os.WriteFile(path, b, 0o600))
	return path
}

func TestKeptChangesReadsTheVersion1Format(t *testing.T) {
	path := changesAt(t, fixtures.V1(t, "changes.json"))

	got, err := keptChanges(path, []host.Branch{header})

	require.NoError(t, err)
	assert.Equal(t, []Change{loginChange("merged")}, got)
}

func TestKeptChangesRefusesANewerVersion(t *testing.T) {
	path := changesAt(t, []byte(`{"v":2,"day":"2026-12-01","changes":[]}`))

	_, err := keptChanges(path, nil)

	assert.EqualError(t, err, "read change records: change records version 2 is newer than this devtrack reads (1); update devtrack")
}
