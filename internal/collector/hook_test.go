package collector

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/hooks"
	"github.com/flockyn/devtrack/test/fixtures"
)

const identity = "test@example.com"

var (
	jakarta = mustLoad("Asia/Jakarta")
	now     = time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
)

// hookLog names the file the test binary appends events to when Git runs it
// as a hook.
const hookLog = "COLLECTOR_TEST_HOOK_LOG"

func TestMain(m *testing.M) {
	if log := os.Getenv(hookLog); log != "" {
		if err := runHook(log, os.Args[1], os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runHook captures hook name in the current directory and appends its events
// to log as JSON lines.
func runHook(log, name string, args []string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	evs, err := newCapturer(filepath.Dir(dir)).Capture(context.Background(), dir, Hook{Name: name, Args: args, Stdin: os.Stdin})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for _, e := range evs {
		if err := enc.Encode(e); err != nil {
			_ = f.Close()
			return err
		}
	}
	return f.Close()
}

// installHooks makes Git run this test binary for every recorded hook in repo
// and returns a function reading, then clearing, the events recorded so far.
func installHooks(t *testing.T, repo string) func() []event.Event {
	t.Helper()
	bin, err := os.Executable()
	require.NoError(t, err)
	dir := t.TempDir()
	for _, name := range hooks.Recorded {
		script := fmt.Sprintf("#!/bin/sh\nexec '%s' %s \"$@\"\n", filepath.ToSlash(bin), name)
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755))
	}
	fixtures.Git(t, repo, "config", "core.hooksPath", filepath.ToSlash(dir))
	log := filepath.Join(t.TempDir(), "events.jsonl")
	t.Setenv(hookLog, log)
	t.Setenv("GORACE", "atexit_sleep_ms=0") // a race build otherwise waits 1s on exit
	return func() []event.Event {
		t.Helper()
		f, err := os.Open(log)
		if os.IsNotExist(err) {
			return nil
		}
		require.NoError(t, err)
		var evs []event.Event
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var e event.Event
			require.NoError(t, json.Unmarshal(sc.Bytes(), &e))
			evs = append(evs, e)
		}
		require.NoError(t, sc.Err())
		require.NoError(t, f.Close())
		require.NoError(t, os.Remove(log))
		return evs
	}
}

// commitFile commits a new file name in repo, with name as the subject.
func commitFile(t *testing.T, repo, name string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(repo, name), []byte(name+"\n"), 0o644))
	fixtures.Git(t, repo, "add", name)
	fixtures.Git(t, repo, "commit", "-q", "-m", name)
}

// kinds returns each event's type and branch, such as "commit feat".
func kinds(evs []event.Event) []string {
	var out []string
	for _, e := range evs {
		out = append(out, strings.TrimSpace(string(e.Type)+" "+e.Branch))
	}
	return out
}

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// newRepo isolates Git and creates the repository "app" on branch main with
// one commit under a new root. It returns the root and the repository.
func newRepo(t *testing.T) (root, repo string) {
	t.Helper()
	fixtures.IsolateGit(t)
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-01T09:30:00+07:00")
	root = t.TempDir()
	repo = filepath.Join(root, "app")
	fixtures.Git(t, root, "init", "-q", "-b", "main", repo)
	fixtures.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "Initial commit")
	return root, repo
}

// newCapturer returns a capturer recording identity under root.
func newCapturer(root string) Capturer {
	return Capturer{
		Scope: Scope{Identities: []string{identity}, Roots: []string{root}},
		Loc:   jakarta,
		Now:   func() time.Time { return now },
	}
}

func capture(t *testing.T, c Capturer, dir string, h Hook) []event.Event {
	t.Helper()
	evs, err := c.Capture(context.Background(), dir, h)
	require.NoError(t, err)
	return evs
}

func TestCapturePostCommit(t *testing.T) {
	root, repo := newRepo(t)
	fixtures.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "Fix login redirect\n\nThe body is not recorded.")
	sha := fixtures.Git(t, repo, "rev-parse", "HEAD")

	evs := capture(t, newCapturer(root), repo, Hook{Name: "post-commit"})
	require.Len(t, evs, 1)
	e := evs[0]
	assert.Equal(t, event.Commit, e.Type)
	assert.Equal(t, sha, e.SHA)
	assert.Equal(t, "Fix login redirect", e.Subject)
	assert.Equal(t, identity, e.Author)
	assert.Equal(t, "main", e.Branch)
	assert.Equal(t, "app", e.Repo)
	assert.Empty(t, e.Remote)
	assert.Equal(t, "2026-12-01T09:30:00+07:00", e.Time.Format(time.RFC3339))
	assert.Equal(t, e.ComputeID(), e.ID)
}

func TestCaptureSkipsCommitsByOtherAuthors(t *testing.T) {
	root, repo := newRepo(t)
	t.Setenv("GIT_AUTHOR_EMAIL", "someone@example.com")
	fixtures.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "Not mine")
	assert.Empty(t, capture(t, newCapturer(root), repo, Hook{Name: "post-commit"}))
}

func TestCaptureSkipsReposOutsideRootsOrExcluded(t *testing.T) {
	root, repo := newRepo(t)
	assert.Empty(t, capture(t, newCapturer(t.TempDir()), repo, Hook{Name: "post-commit"}))

	c := newCapturer(root)
	c.Scope.Exclude = []string{filepath.Join(root, "app")}
	assert.Empty(t, capture(t, c, repo, Hook{Name: "post-commit"}))
}

func TestCaptureNamesRepoByAlias(t *testing.T) {
	root, repo := newRepo(t)
	c := newCapturer(root)
	c.Scope.Aliases = map[string]string{repo: "shop"}
	evs := capture(t, c, repo, Hook{Name: "post-commit"})
	require.Len(t, evs, 1)
	assert.Equal(t, "shop", evs[0].Repo)
}

func TestCaptureRecordsRemoteWithoutCredentials(t *testing.T) {
	root, repo := newRepo(t)
	fixtures.Git(t, repo, "remote", "add", "origin", "https://user:token@example.com/team/app.git")
	evs := capture(t, newCapturer(root), repo, Hook{Name: "post-commit"})
	require.Len(t, evs, 1)
	assert.Equal(t, "https://example.com/team/app.git", evs[0].Remote)
}

const nullSHA = "0000000000000000000000000000000000000000"

func TestCapturePostCheckoutRecordsBranchSwitches(t *testing.T) {
	root, repo := newRepo(t)
	prev := fixtures.Git(t, repo, "rev-parse", "HEAD")
	fixtures.Git(t, repo, "switch", "-q", "-c", "feature/login")
	fixtures.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "Work")
	next := fixtures.Git(t, repo, "rev-parse", "HEAD")
	c := newCapturer(root)

	evs := capture(t, c, repo, Hook{Name: "post-checkout", Args: []string{prev, next, "1"}})
	require.Len(t, evs, 1)
	e := evs[0]
	assert.Equal(t, event.Checkout, e.Type)
	assert.Equal(t, next, e.SHA)
	assert.Equal(t, "feature/login", e.Branch)
	assert.Equal(t, identity, e.Author)
	assert.Equal(t, "app", e.Repo)
	assert.Equal(t, "2026-12-01T10:00:00+07:00", e.Time.Format(time.RFC3339))
	assert.Empty(t, e.Subject)

	fixtures.Git(t, repo, "switch", "-q", "--detach")
	evs = capture(t, c, repo, Hook{Name: "post-checkout", Args: []string{next, next, "1"}})
	require.Len(t, evs, 1)
	assert.Empty(t, evs[0].Branch, "detached HEAD")
}

func TestCapturePostCheckoutSkipsOthers(t *testing.T) {
	root, repo := newRepo(t)
	sha := fixtures.Git(t, repo, "rev-parse", "HEAD")
	c := newCapturer(root)
	tests := map[string][]string{
		"file checkout": {sha, sha, "0"},
		"clone":         {nullSHA, sha, "1"},
		"no arguments":  nil,
	}
	for name, args := range tests {
		assert.Empty(t, capture(t, c, repo, Hook{Name: "post-checkout", Args: args}), name)
	}

	t.Setenv("GIT_AUTHOR_EMAIL", "someone@example.com")
	assert.Empty(t, capture(t, c, repo, Hook{Name: "post-checkout", Args: []string{sha, sha, "1"}}), "other identity")
}

func TestCaptureRecordsOnlyTheRewriteOfARebase(t *testing.T) {
	tests := map[string]struct {
		args   []string
		branch string
	}{
		"merge": {args: []string{"rebase", "-q", "main"}, branch: "feat"},
		// The apply backend runs post-rewrite before it returns to the branch.
		"apply": {args: []string{"rebase", "-q", "--apply", "main"}},
	}
	for backend, tt := range tests {
		t.Run(backend, func(t *testing.T) {
			_, repo := newRepo(t)
			recorded := installHooks(t, repo)
			fixtures.Git(t, repo, "switch", "-q", "-c", "feat")
			commitFile(t, repo, "one")
			commitFile(t, repo, "two")
			fixtures.Git(t, repo, "switch", "-q", "main")
			commitFile(t, repo, "main")
			fixtures.Git(t, repo, "switch", "-q", "feat")
			assert.Equal(t, []string{"checkout feat", "commit feat", "commit feat", "checkout main", "commit main", "checkout feat"}, kinds(recorded()))

			fixtures.Git(t, repo, tt.args...)
			evs := recorded()
			require.Len(t, evs, 1, kinds(evs))
			assert.Equal(t, event.Rewrite, evs[0].Type)
			assert.Equal(t, "rebase", evs[0].Text)
			assert.Equal(t, tt.branch, evs[0].Branch)

			fixtures.Git(t, repo, "switch", "-q", "--detach")
			fixtures.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "Detached")
			assert.Equal(t, []string{"checkout", "commit"}, kinds(recorded()))
		})
	}
}

func TestCapturePostMerge(t *testing.T) {
	root, repo := newRepo(t)
	fixtures.Git(t, repo, "switch", "-q", "-c", "feature")
	fixtures.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "Feature work")
	fixtures.Git(t, repo, "switch", "-q", "main")
	fixtures.Git(t, repo, "merge", "-q", "--no-ff", "-m", "Merge branch 'feature'", "feature")
	sha := fixtures.Git(t, repo, "rev-parse", "HEAD")

	evs := capture(t, newCapturer(root), repo, Hook{Name: "post-merge", Args: []string{"0"}})
	require.Len(t, evs, 1)
	e := evs[0]
	assert.Equal(t, event.Merge, e.Type)
	assert.Equal(t, sha, e.SHA)
	assert.Equal(t, "main", e.Branch)
	assert.Equal(t, "Merge branch 'feature'", e.Subject)
	assert.Equal(t, identity, e.Author)
	assert.Equal(t, "2026-12-01T10:00:00+07:00", e.Time.Format(time.RFC3339))
}

func TestCapturePostRewrite(t *testing.T) {
	root, repo := newRepo(t)
	old := fixtures.Git(t, repo, "rev-parse", "HEAD")
	fixtures.Git(t, repo, "commit", "-q", "--amend", "--allow-empty", "-m", "Amended")
	sha := fixtures.Git(t, repo, "rev-parse", "HEAD")
	c := newCapturer(root)

	evs := capture(t, c, repo, Hook{Name: "post-rewrite", Args: []string{"amend"}, Stdin: strings.NewReader(old + " " + sha + "\n")})
	require.Len(t, evs, 1)
	e := evs[0]
	assert.Equal(t, event.Rewrite, e.Type)
	assert.Equal(t, sha, e.SHA)
	assert.Equal(t, "main", e.Branch)
	assert.Equal(t, "Amended", e.Subject)
	assert.Equal(t, "amend", e.Text)
	assert.Equal(t, identity, e.Author)

	assert.Empty(t, capture(t, c, repo, Hook{Name: "post-rewrite"}), "no command")
	t.Setenv("GIT_AUTHOR_EMAIL", "someone@example.com")
	assert.Empty(t, capture(t, c, repo, Hook{Name: "post-rewrite", Args: []string{"rebase"}}), "other identity")
}

func TestCapturePrePush(t *testing.T) {
	root, repo := newRepo(t)
	sha := fixtures.Git(t, repo, "rev-parse", "HEAD")
	stdin := "refs/heads/feature/login " + sha + " refs/heads/feature/login " + nullSHA + "\n" +
		"refs/tags/v1.0.0 " + sha + " refs/tags/v1.0.0 " + nullSHA + "\n" +
		"(delete) " + nullSHA + " refs/heads/old " + sha + "\n"
	h := Hook{
		Name:  "pre-push",
		Args:  []string{"origin", "https://user:token@example.com/team/app.git"},
		Stdin: strings.NewReader(stdin),
	}

	evs := capture(t, newCapturer(root), repo, h)
	require.Len(t, evs, 2)
	for _, e := range evs {
		assert.Equal(t, event.Push, e.Type)
		assert.Equal(t, sha, e.SHA)
		assert.Equal(t, "https://example.com/team/app.git", e.Remote)
		assert.Equal(t, identity, e.Author)
		assert.Equal(t, "app", e.Repo)
		assert.Equal(t, "2026-12-01T10:00:00+07:00", e.Time.Format(time.RFC3339))
	}
	assert.Equal(t, "feature/login", evs[0].Branch)
	assert.Equal(t, "refs/heads/feature/login", evs[0].Ref)
	assert.Empty(t, evs[1].Branch)
	assert.Equal(t, "refs/tags/v1.0.0", evs[1].Ref)
	assert.NotEqual(t, evs[0].ID, evs[1].ID)
}

func TestCapturePrePushSkipsOthers(t *testing.T) {
	root, repo := newRepo(t)
	c := newCapturer(root)
	args := []string{"origin", "https://example.com/team/app.git"}
	assert.Empty(t, capture(t, c, repo, Hook{Name: "pre-push", Args: args, Stdin: strings.NewReader("")}), "nothing pushed")
	assert.Empty(t, capture(t, c, repo, Hook{Name: "pre-push", Args: args}), "no stdin")

	sha := fixtures.Git(t, repo, "rev-parse", "HEAD")
	t.Setenv("GIT_AUTHOR_EMAIL", "someone@example.com")
	line := "refs/heads/main " + sha + " refs/heads/main " + nullSHA + "\n"
	assert.Empty(t, capture(t, c, repo, Hook{Name: "pre-push", Args: args, Stdin: strings.NewReader(line)}), "other identity")
}

func TestCaptureRedactsSubjectsAndBranches(t *testing.T) {
	root, repo := newRepo(t)
	fixtures.Git(t, repo, "switch", "-q", "-c", "fix/customer-42")
	fixtures.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "Fix Customer-42 invoice")
	sha := fixtures.Git(t, repo, "rev-parse", "HEAD")
	c := newCapturer(root)
	r, err := NewRedactor([]string{`(?i)customer-\d+`})
	require.NoError(t, err)
	c.Redact = r

	evs := capture(t, c, repo, Hook{Name: "post-commit"})
	require.Len(t, evs, 1)
	assert.Equal(t, "Fix [REDACTED] invoice", evs[0].Subject)
	assert.Equal(t, "fix/[REDACTED]", evs[0].Branch)
	assert.Equal(t, evs[0].ComputeID(), evs[0].ID)

	line := "refs/heads/fix/customer-42 " + sha + " refs/heads/fix/customer-42 " + nullSHA + "\n"
	evs = capture(t, c, repo, Hook{Name: "pre-push", Args: []string{"origin", "/srv/app.git"}, Stdin: strings.NewReader(line)})
	require.Len(t, evs, 1)
	assert.Equal(t, "fix/[REDACTED]", evs[0].Branch)
	assert.Equal(t, "refs/heads/fix/[REDACTED]", evs[0].Ref)
}

func TestStripCredentials(t *testing.T) {
	tests := map[string]string{
		"https://user:token@example.com/team/app.git": "https://example.com/team/app.git",
		"https://token@example.com/team/app.git":      "https://example.com/team/app.git",
		"http://example.com/app.git":                  "http://example.com/app.git",
		"ssh://git:secret@example.com/team/app.git":   "ssh://git@example.com/team/app.git",
		"ssh://git@example.com:2222/team/app.git":     "ssh://git@example.com:2222/team/app.git",
		"git@example.com:team/app.git":                "git@example.com:team/app.git",
		"/srv/git/app.git":                            "/srv/git/app.git",
		"https://exa mple.com/%zz":                    "",
	}
	for in, want := range tests {
		assert.Equal(t, want, stripCredentials(in), in)
	}
}
