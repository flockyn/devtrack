package logrepo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
)

var jakarta = time.FixedZone("WIB", 7*60*60)

func at(day, hour int) time.Time {
	return time.Date(2026, 12, day, hour, 0, 0, 0, jakarta)
}

func note(text string, t time.Time) event.Event {
	return event.Event{Type: event.Note, Time: t, Kind: "work", Text: text}.Sealed()
}

// machine is one workstation: a store, a state dir and a log repo clone path.
type machine struct {
	store *store.Store
	repo  *Repo
	cfg   config.LogRepo
	state string
}

// newRemote returns the path of a new bare repository.
func newRemote(t *testing.T) string {
	t.Helper()
	fixtures.IsolateGit(t)
	remote := filepath.Join(t.TempDir(), "log.git")
	fixtures.Git(t, t.TempDir(), "init", "-q", "--bare", remote)
	return remote
}

func newMachine(t *testing.T, remote string) machine {
	t.Helper()
	dir := t.TempDir()
	paths := platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}
	s := store.New(paths, jakarta)
	cfg := config.LogRepo{Path: filepath.Join(dir, "log"), Remote: remote}
	return machine{store: s, repo: New(cfg, s, paths.State), cfg: cfg, state: paths.State}
}

// remoteFile returns the content of path on the remote's default branch.
func remoteFile(t *testing.T, remote, path string) string {
	t.Helper()
	return fixtures.Git(t, remote, "show", "HEAD:"+path)
}

func lineIDs(t *testing.T, content string) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Fields(content) {
		var e event.Event
		require.NoError(t, json.Unmarshal([]byte(line), &e))
		out = append(out, e.ID)
	}
	return out
}

func TestSyncClonesAndPushesTheDay(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	a, b := note("a", at(1, 9)), note("b", at(1, 10))
	require.NoError(t, m.store.Append(t.Context(), a, b))

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	assert.Equal(t, []string{a.ID, b.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/01.jsonl")))
	assert.Equal(t, "chore: events through 2026-12-01", fixtures.Git(t, remote, "log", "-1", "--format=%s"))
}

func TestSyncClonesUnderHomeForATildePath(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())
	cfg := config.LogRepo{Path: "~/worklog", Remote: remote}
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))

	require.NoError(t, New(cfg, m.store, m.state).Sync(t.Context(), at(1, 18)))

	assert.DirExists(t, filepath.Join(home, "worklog", ".git"))
	assert.NoDirExists(t, "~")
}

func TestSyncRefusesACloneOfAnotherRemote(t *testing.T) {
	old, remote := newRemote(t), newRemote(t)
	m := newMachine(t, old)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	head := fixtures.Git(t, old, "rev-parse", "HEAD")
	cfg := config.LogRepo{Path: m.cfg.Path, Remote: remote}
	require.NoError(t, m.store.Append(t.Context(), note("b", at(2, 9))))

	err := New(cfg, m.store, m.state).Sync(t.Context(), at(2, 18))

	require.Error(t, err)
	assert.Contains(t, err.Error(), old)
	assert.Contains(t, err.Error(), remote)
	assert.Equal(t, head, fixtures.Git(t, old, "rev-parse", "HEAD"))
	assert.Empty(t, fixtures.Git(t, remote, "for-each-ref"))
	assert.Equal(t, head, fixtures.Git(t, m.cfg.Path, "rev-parse", "HEAD"), "nothing is committed")
}

func TestSyncMergesWithTheRepoDayByID(t *testing.T) {
	remote := newRemote(t)
	other, m := newMachine(t, remote), newMachine(t, remote)
	shared, x, b := note("shared", at(1, 9)), note("x", at(1, 8)), note("b", at(1, 11))
	require.NoError(t, other.store.Append(t.Context(), x, shared))
	require.NoError(t, other.repo.Sync(t.Context(), at(1, 18)))
	require.NoError(t, m.store.Append(t.Context(), shared, b))

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	assert.Equal(t, []string{x.ID, shared.ID, b.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/01.jsonl")))
}

func TestSyncRebasesWhenThePushIsRejected(t *testing.T) {
	remote := newRemote(t)
	other, m := newMachine(t, remote), newMachine(t, remote)
	a, b, c := note("a", at(1, 9)), note("b", at(2, 9)), note("c", at(1, 10))
	require.NoError(t, other.store.Append(t.Context(), a))
	require.NoError(t, other.repo.Sync(t.Context(), at(1, 18)))
	require.NoError(t, m.store.Append(t.Context(), b))
	require.NoError(t, m.repo.Sync(t.Context(), at(2, 18)))
	require.NoError(t, other.store.Append(t.Context(), c))

	require.NoError(t, other.repo.Sync(t.Context(), at(1, 18)))

	assert.Equal(t, []string{a.ID, c.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/01.jsonl")))
	assert.Equal(t, []string{b.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/02.jsonl")))
}

func TestSyncRebasesOverTheSameDayFromAnotherMachine(t *testing.T) {
	remote := newRemote(t)
	other, m := newMachine(t, remote), newMachine(t, remote)
	a, b, c := note("a", at(1, 9)), note("b", at(1, 10)), note("c", at(1, 11))
	require.NoError(t, other.store.Append(t.Context(), a))
	require.NoError(t, other.repo.Sync(t.Context(), at(1, 18)))
	require.NoError(t, m.store.Append(t.Context(), b))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	require.NoError(t, other.store.Append(t.Context(), c))

	require.NoError(t, other.repo.Sync(t.Context(), at(1, 18)))

	assert.ElementsMatch(t, []string{a.ID, b.ID, c.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/01.jsonl")))
}

func TestSyncTwicePushesNothingTheSecondTime(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	head := fixtures.Git(t, remote, "rev-parse", "HEAD")

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	assert.Equal(t, head, fixtures.Git(t, remote, "rev-parse", "HEAD"))
}

// unchanged makes path look untouched since before the last sync.
func unchanged(t *testing.T, path string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(path, old, old))
}

func TestSyncStartsAtTheCheckpointDay(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	a, c := note("a", at(1, 9)), note("c", at(3, 9))
	require.NoError(t, m.store.Append(t.Context(), a, c))
	require.NoError(t, m.repo.Sync(t.Context(), at(3, 18)))
	late, d, next := note("late", at(1, 10)), note("d", at(3, 20)), note("next", at(4, 9))
	require.NoError(t, m.store.Append(t.Context(), late, d, next))
	unchanged(t, m.store.Path(at(1, 0)))

	require.NoError(t, New(m.cfg, m.store, m.state).Sync(t.Context(), at(3, 23)))

	assert.Equal(t, []string{a.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/01.jsonl")), "unchanged days before the checkpoint are not read again")
	assert.Equal(t, []string{c.ID, d.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/03.jsonl")), "the checkpoint day is read again")
	assert.NotContains(t, fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD"), "events/2026/12/04.jsonl")
}

func TestSyncCatchesUpDaysMissedWhileOffline(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	offline := remote + ".offline"
	require.NoError(t, os.Rename(remote, offline))
	b, c, d := note("b", at(2, 9)), note("c", at(3, 9)), note("d", at(4, 9))
	require.NoError(t, m.store.Append(t.Context(), b))
	require.Error(t, m.repo.Sync(t.Context(), at(2, 18)))
	require.NoError(t, m.store.Append(t.Context(), c))
	require.Error(t, m.repo.Sync(t.Context(), at(3, 18)))
	backdated := note("backdated", at(2, 15))
	require.NoError(t, os.Rename(offline, remote))
	require.NoError(t, m.store.Append(t.Context(), d, backdated))

	require.NoError(t, m.repo.Sync(t.Context(), at(4, 18)))

	assert.Equal(t, []string{b.ID, backdated.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/02.jsonl")))
	assert.Equal(t, []string{c.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/03.jsonl")))
	assert.Equal(t, []string{d.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/04.jsonl")))
}

func TestSyncLeavesRemoteModeFilesAlone(t *testing.T) {
	remote := newRemote(t)
	server := filepath.Join(t.TempDir(), "server")
	fixtures.Git(t, t.TempDir(), "clone", "-q", remote, server)
	serverNote := string(encode(t, note("from telegram", at(1, 8))))
	path := filepath.Join(server, "events", "2026", "12", "01.remote.jsonl")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(serverNote), 0o644))
	fixtures.Git(t, server, "add", ".")
	fixtures.Git(t, server, "commit", "-q", "-m", "remote note")
	fixtures.Git(t, server, "push", "-q", "origin", "HEAD")
	m := newMachine(t, remote)
	a := note("a", at(1, 9))
	require.NoError(t, m.store.Append(t.Context(), a))

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	assert.Equal(t, strings.TrimSpace(serverNote), remoteFile(t, remote, "events/2026/12/01.remote.jsonl"))
	assert.Equal(t, []string{a.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/01.jsonl")))
}

func encode(t *testing.T, e event.Event) []byte {
	t.Helper()
	b, err := json.Marshal(e)
	require.NoError(t, err)
	return append(b, '\n')
}

func TestSyncWithNoEventsPushesNothing(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	assert.Empty(t, fixtures.Git(t, remote, "for-each-ref"))
}

// commitFile writes content to name in the clone at dir and commits it.
func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	fixtures.Git(t, dir, "add", name)
	fixtures.Git(t, dir, "commit", "-q", "-m", "edit "+name)
}

func TestSyncAbortsARebaseThatConflicts(t *testing.T) {
	remote := newRemote(t)
	server := filepath.Join(t.TempDir(), "server")
	fixtures.Git(t, t.TempDir(), "clone", "-q", remote, server)
	commitFile(t, server, "README.md", "log\n")
	fixtures.Git(t, server, "push", "-q", "origin", "HEAD")
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	commitFile(t, m.cfg.Path, "README.md", "mine\n")
	fixtures.Git(t, server, "pull", "-q", "origin", fixtures.Git(t, server, "symbolic-ref", "--short", "HEAD"))
	commitFile(t, server, "README.md", "theirs\n")
	fixtures.Git(t, server, "push", "-q", "origin", "HEAD")
	b := note("b", at(2, 9))
	require.NoError(t, m.store.Append(t.Context(), b))

	require.Error(t, m.repo.Sync(t.Context(), at(2, 18)))

	gitDir := filepath.Join(m.cfg.Path, ".git")
	assert.NoDirExists(t, filepath.Join(gitDir, "rebase-merge"))
	assert.NoDirExists(t, filepath.Join(gitDir, "rebase-apply"))
	cp, err := readCheckpoint(m.state)
	require.NoError(t, err)
	assert.True(t, cp.day.Equal(at(1, 18)), "the checkpoint stays at %v, got %v", at(1, 18), cp.day)

	commitFile(t, server, "README.md", "mine\n")
	fixtures.Git(t, server, "push", "-q", "origin", "HEAD")

	require.NoError(t, m.repo.Sync(t.Context(), at(2, 18)))

	assert.Equal(t, []string{b.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/02.jsonl")))
}

func TestSyncPushesABackdatedEntryForASyncedDay(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	a, c := note("a", at(1, 9)), note("c", at(3, 9))
	require.NoError(t, m.store.Append(t.Context(), a, c))
	require.NoError(t, m.repo.Sync(t.Context(), at(3, 18)))
	backdated := note("backdated", at(1, 15))
	require.NoError(t, m.store.Append(t.Context(), backdated))

	require.NoError(t, m.repo.Sync(t.Context(), at(4, 18)))

	assert.Equal(t, []string{a.ID, backdated.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/01.jsonl")))
}

func TestSyncPushesTheRemovalOfAnOlderNote(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	a, c := note("a", at(1, 9)), note("c", at(3, 9))
	require.NoError(t, m.store.Append(t.Context(), a, c))
	require.NoError(t, m.repo.Sync(t.Context(), at(3, 18)))
	removed := event.Remove(a, at(4, 9))
	require.NoError(t, m.store.Append(t.Context(), removed))

	require.NoError(t, m.repo.Sync(t.Context(), at(4, 18)))

	assert.Equal(t, []string{a.ID, removed.ID}, lineIDs(t, remoteFile(t, remote, "events/2026/12/01.jsonl")))
}

func TestSyncAfterABackdatedPushPushesNothingNew(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9)), note("c", at(3, 9))))
	require.NoError(t, m.repo.Sync(t.Context(), at(3, 18)))
	require.NoError(t, m.store.Append(t.Context(), note("backdated", at(1, 15))))
	require.NoError(t, m.repo.Sync(t.Context(), at(4, 18)))
	head := fixtures.Git(t, remote, "rev-parse", "HEAD")

	require.NoError(t, m.repo.Sync(t.Context(), at(4, 18)))

	assert.Equal(t, head, fixtures.Git(t, remote, "rev-parse", "HEAD"))
}

func TestLastPushIsWhenTheLastPushingSyncStarted(t *testing.T) {
	m := newMachine(t, newRemote(t))
	last, err := LastPush(m.state)
	require.NoError(t, err)
	assert.True(t, last.IsZero(), "nothing pushed yet")

	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	before := time.Now()
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	last, err = LastPush(m.state)
	require.NoError(t, err)
	assert.False(t, last.Before(before), "last push %v is before the sync %v", last, before)
	assert.False(t, last.After(time.Now()))
}

func TestSyncPublishesTheSettingsInPlaceOfTheOldOnes(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	m.repo.Settings = map[string][]byte{"prompt.md": []byte("old\n"), "weekly-days/day.md.tmpl": []byte("## {{.Heading}}\n")}
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	m.repo.Settings = map[string][]byte{"prompt.md": []byte("new\n"), "daily/day.md.tmpl": []byte("## {{.Heading}}\n")}

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	assert.Equal(t, "daily/day.md.tmpl\nprompt.md", fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD:.devtrack"))
	assert.Equal(t, "new", remoteFile(t, remote, ".devtrack/prompt.md"))
}

func TestCommitPushesTheWrittenEventsAndTheFilesInOneCommit(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	m.repo.Settings = map[string][]byte{"prompt.md": []byte("Merge it.\n")}
	require.NoError(t, m.repo.Write(t.Context(), at(1, 18)))
	assert.Empty(t, fixtures.Git(t, remote, "for-each-ref"), "writing pushes nothing")

	require.NoError(t, m.repo.Commit(t.Context(), "docs: 2026-12-01", File{Path: "logs/2026/12-01.md", Content: []byte("# Log\n")}))

	assert.Equal(t, "docs: 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"), "one commit")
	assert.Equal(t, ".devtrack/prompt.md\nevents/2026/12/01.jsonl\nlogs/2026/12-01.md",
		fixtures.Git(t, remote, "ls-tree", "-r", "--name-only", "HEAD"))
	assert.Equal(t, "# Log", remoteFile(t, remote, "logs/2026/12-01.md"))
	last, err := LastPush(m.state)
	require.NoError(t, err)
	assert.False(t, last.IsZero(), "the checkpoint is set")
}

func TestCommitAfterWritingADayBeforeTheCheckpointCommitsTheFiles(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9)), note("c", at(3, 9))))
	require.NoError(t, m.repo.Sync(t.Context(), at(3, 18)))
	unchanged(t, m.store.Path(at(1, 0)))
	require.NoError(t, m.repo.Write(t.Context(), at(1, 18)))

	require.NoError(t, m.repo.Commit(t.Context(), "docs: 2026-12-01", File{Path: "logs/2026/12-01.md", Content: []byte("# Log\n")}))

	assert.Equal(t, "docs: 2026-12-01", fixtures.Git(t, remote, "log", "-1", "--format=%s"))
	assert.Equal(t, "# Log", remoteFile(t, remote, "logs/2026/12-01.md"))
}

func TestSyncWithAlwaysCommitPushesAnEmptyCommitWhenNothingChanged(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	require.NoError(t, m.store.Append(t.Context(), note("a", at(1, 9))))
	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))
	tree := fixtures.Git(t, remote, "rev-parse", "HEAD^{tree}")
	before, err := LastPush(m.state)
	require.NoError(t, err)
	m.repo.AlwaysCommit = true

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 19)))

	assert.Equal(t, "chore: events through 2026-12-01\nchore: events through 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"))
	assert.Equal(t, tree, fixtures.Git(t, remote, "rev-parse", "HEAD^{tree}"), "the commit is empty")
	after, err := LastPush(m.state)
	require.NoError(t, err)
	assert.True(t, after.After(before), "the checkpoint is updated")
}

func TestSyncWithAlwaysCommitPushesACommitWhenThereAreNoEvents(t *testing.T) {
	remote := newRemote(t)
	m := newMachine(t, remote)
	m.repo.AlwaysCommit = true

	require.NoError(t, m.repo.Sync(t.Context(), at(1, 18)))

	assert.Equal(t, "chore: events through 2026-12-01", fixtures.Git(t, remote, "log", "--format=%s"))
}

// syncEmptyAfterARejectedPush syncs other with AlwaysCommit and nothing new
// after m pushed, so its empty commit is rebased, and returns the remote's
// commit subjects. A backend other than "" is set as other's rebase.backend.
func syncEmptyAfterARejectedPush(t *testing.T, backend string) string {
	t.Helper()
	remote := newRemote(t)
	other, m := newMachine(t, remote), newMachine(t, remote)
	require.NoError(t, other.store.Append(t.Context(), note("a", at(1, 9))))
	require.NoError(t, other.repo.Sync(t.Context(), at(1, 18)))
	require.NoError(t, m.store.Append(t.Context(), note("b", at(2, 9))))
	require.NoError(t, m.repo.Sync(t.Context(), at(2, 18)))
	if backend != "" {
		fixtures.Git(t, other.cfg.Path, "config", "rebase.backend", backend)
	}
	other.repo.AlwaysCommit = true

	require.NoError(t, other.repo.Sync(t.Context(), at(1, 19)))

	return fixtures.Git(t, remote, "log", "--format=%s")
}

func TestSyncWithAlwaysCommitKeepsTheEmptyCommitWhenThePushIsRejected(t *testing.T) {
	assert.Equal(t, "chore: events through 2026-12-01\nchore: events through 2026-12-02\nchore: events through 2026-12-01", syncEmptyAfterARejectedPush(t, ""))
}

func TestSyncWithAlwaysCommitKeepsTheEmptyCommitWithTheApplyRebaseBackend(t *testing.T) {
	assert.Equal(t, "chore: events through 2026-12-01\nchore: events through 2026-12-02\nchore: events through 2026-12-01", syncEmptyAfterARejectedPush(t, "apply"))
}
