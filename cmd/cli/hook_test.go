package cli

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
)

// useHookRepo isolates Git, writes a config tracking test@example.com under a
// new root, creates the repository "app" there with one commit, and changes
// into it. It returns the store.
func useHookRepo(t testing.TB) *store.Store {
	t.Helper()
	return useHookRepoWith(t, "")
}

// useHookRepoWith is useHookRepo with extra config at the end of the file.
func useHookRepoWith(t testing.TB, extra string) *store.Store {
	t.Helper()
	fixtures.IsolateGit(t)
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-01T09:30:00+07:00")
	root := t.TempDir()
	s := useNotes(t, "identities = [\"test@example.com\"]\n[collect]\nroots = ["+strconv.Quote(root)+"]\n"+extra)
	repo := filepath.Join(root, "app")
	fixtures.Git(t, root, "init", "-q", "-b", "main", repo)
	fixtures.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "Fix login redirect")
	t.Chdir(repo)
	return s
}

// hookLog returns the hook error log in the state dir, or "" when it is missing.
func hookLog(t testing.TB) string {
	t.Helper()
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	b, err := os.ReadFile(filepath.Join(paths.State, "hook.log"))
	if os.IsNotExist(err) {
		return ""
	}
	require.NoError(t, err)
	return string(b)
}

func TestHookRecordsCommit(t *testing.T) {
	s := useHookRepo(t)
	out, err := run(t, "dev", "hook", "post-commit")
	require.NoError(t, err)
	assert.Empty(t, out)

	evs := day(t, s, "2026-12-01")
	require.Len(t, evs, 1)
	assert.Equal(t, event.Commit, evs[0].Type)
	assert.Equal(t, "app", evs[0].Repo)
	assert.Equal(t, "Fix login redirect", evs[0].Subject)
	assert.Empty(t, hookLog(t))
}

// commitLoginFile commits a new file in the current repository.
func commitLoginFile(t *testing.T) {
	t.Helper()
	require.NoError(t, os.WriteFile("login.go", []byte("package login\n"), 0o644))
	fixtures.Git(t, ".", "add", "login.go")
	fixtures.Git(t, ".", "commit", "-q", "-m", "Add login", "-m", "The login page.")
}

// diffsOf returns the records of the store's day date.
func diffsOf(t *testing.T, s *store.Store, date string) []diffs.Record {
	t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, date, jakarta)
	require.NoError(t, err)
	rs, err := s.Diffs(context.Background(), d.Add(12*time.Hour))
	require.NoError(t, err)
	return rs
}

func TestHookRecordsTheCommitsChanges(t *testing.T) {
	s := useHookRepoWith(t, "[diffs]\nmode = \"lines\"\n")
	commitLoginFile(t)

	_, err := run(t, "dev", "hook", "post-commit")
	require.NoError(t, err)

	rs := diffsOf(t, s, "2026-12-01")
	require.Len(t, rs, 1)
	assert.Equal(t, "app", rs[0].Repo)
	assert.Equal(t, "lines", rs[0].Mode)
	assert.Equal(t, "The login page.", rs[0].Body)
	require.Len(t, rs[0].Files, 1)
	assert.Equal(t, []string{"@@ -0,0 +1 @@", "+package login"}, rs[0].Files[0].Hunks)
	assert.Empty(t, hookLog(t))
}

func TestHookWithDiffsOffRecordsNoChanges(t *testing.T) {
	s := useHookRepo(t)
	commitLoginFile(t)

	_, err := run(t, "dev", "hook", "post-commit")
	require.NoError(t, err)

	assert.Len(t, day(t, s, "2026-12-01"), 1)
	assert.Empty(t, diffsOf(t, s, "2026-12-01"))
}

func TestHookOutOfTimeForChangesStillRecordsTheCommit(t *testing.T) {
	s := useHookRepoWith(t, "[diffs]\nmode = \"lines\"\n")
	commitLoginFile(t)
	old := diffBudget
	diffBudget = time.Nanosecond
	t.Cleanup(func() { diffBudget = old })

	_, err := run(t, "dev", "hook", "post-commit")
	require.NoError(t, err)

	assert.Len(t, day(t, s, "2026-12-01"), 1)
	assert.Empty(t, diffsOf(t, s, "2026-12-01"))
	sha := fixtures.Git(t, ".", "rev-parse", "HEAD")[:7]
	assert.Contains(t, hookLog(t), "post-commit: changes of "+sha+": ")
}

func TestHookReadsPushedRefs(t *testing.T) {
	s := useHookRepo(t)
	sha := fixtures.Git(t, ".", "rev-parse", "HEAD")
	line := "refs/heads/main " + sha + " refs/heads/main " + strings.Repeat("0", 40) + "\n"
	out, err := runInput(t, line, "hook", "pre-push", "origin", "https://example.com/team/app.git")
	require.NoError(t, err)
	assert.Empty(t, out)

	evs := day(t, s, time.Now().In(jakarta).Format(time.DateOnly))
	require.Len(t, evs, 1)
	assert.Equal(t, event.Push, evs[0].Type)
	assert.Equal(t, "refs/heads/main", evs[0].Ref)
}

func TestHookNeverFailsAndLogsErrors(t *testing.T) {
	tests := map[string]func(t *testing.T) []string{
		"not a repository": func(t *testing.T) []string {
			useHookRepo(t)
			plain := filepath.Join("..", "plain")
			require.NoError(t, os.Mkdir(plain, 0o755))
			t.Chdir(plain)
			return []string{"hook", "post-commit"}
		},
		"invalid config": func(t *testing.T) []string {
			writeConfig(t, useHome(t), "version = 1\ntimezone = \"Nowhere/Land\"\n")
			return []string{"hook", "post-commit"}
		},
		"no hook name": func(t *testing.T) []string {
			useHome(t)
			return []string{"hook"}
		},
	}
	for name, setup := range tests {
		t.Run(name, func(t *testing.T) {
			args := setup(t)
			out, err := runInput(t, "", args...)
			require.NoError(t, err)
			assert.Empty(t, out)
			assert.NotEmpty(t, hookLog(t))
		})
	}
}

func TestHookLogNamesHookAndError(t *testing.T) {
	writeConfig(t, useHome(t), "version = 1\ntimezone = \"Nowhere/Land\"\n")
	_, err := run(t, "dev", "hook", "post-merge", "0")
	require.NoError(t, err)
	log := hookLog(t)
	assert.Contains(t, log, " post-merge: ")
	assert.Contains(t, log, "unknown time zone")
	assert.True(t, strings.HasSuffix(log, "\n"))
}

func TestHookLogIsCapped(t *testing.T) {
	writeConfig(t, useHome(t), "version = 1\ntimezone = \"Nowhere/Land\"\n")
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(paths.State, 0o700))
	big := strings.Repeat("x", hookLogLimit+1)
	require.NoError(t, os.WriteFile(filepath.Join(paths.State, "hook.log"), []byte(big), 0o600))

	_, err = run(t, "dev", "hook", "post-commit")
	require.NoError(t, err)
	log := hookLog(t)
	assert.Less(t, len(log), hookLogLimit)
	assert.True(t, strings.Contains(log, " post-commit: "), "the log names the hook")
}

func TestHookStopsAtTheBudget(t *testing.T) {
	useHookRepo(t)
	budget := hookBudget
	hookBudget = 100 * time.Millisecond
	t.Cleanup(func() { hookBudget = budget })
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(paths.State, 0o700))
	lock, err := platform.Lock(context.Background(), filepath.Join(paths.State, store.LockFileName))
	require.NoError(t, err)
	defer func() { _ = lock.Close() }()

	start := time.Now()
	_, err = run(t, "dev", "hook", "post-commit")
	require.NoError(t, err)
	assert.Less(t, time.Since(start), 2*time.Second)
	assert.Contains(t, hookLog(t), "deadline exceeded")
}

func TestHookIsHidden(t *testing.T) {
	out, err := run(t, "dev", "--help")
	require.NoError(t, err)
	assert.Contains(t, out, "\n  install ")
	assert.NotContains(t, out, "\n  hook ")
}

func BenchmarkHookPostCommit(b *testing.B) {
	useHookRepo(b)
	for b.Loop() {
		if _, err := run(b, "dev", "hook", "post-commit"); err != nil {
			b.Fatal(err)
		}
	}
	if log := hookLog(b); log != "" {
		b.Fatal(log)
	}
}
