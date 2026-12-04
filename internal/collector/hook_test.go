package collector

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/test/fixtures"
)

const identity = "test@example.com"

var (
	jakarta = mustLoad("Asia/Jakarta")
	now     = time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
)

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// git runs git in dir and returns its trimmed output.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
	return strings.TrimSpace(string(out))
}

// newRepo isolates Git and creates the repository "app" on branch main with
// one commit under a new root. It returns the root and the repository.
func newRepo(t *testing.T) (root, repo string) {
	t.Helper()
	fixtures.IsolateGit(t)
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-01T09:30:00+07:00")
	root = t.TempDir()
	repo = filepath.Join(root, "app")
	git(t, root, "init", "-q", "-b", "main", repo)
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "Initial commit")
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
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "Fix login redirect\n\nThe body is not recorded.")
	sha := git(t, repo, "rev-parse", "HEAD")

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
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "Not mine")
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
	git(t, repo, "remote", "add", "origin", "https://user:token@example.com/team/app.git")
	evs := capture(t, newCapturer(root), repo, Hook{Name: "post-commit"})
	require.Len(t, evs, 1)
	assert.Equal(t, "https://example.com/team/app.git", evs[0].Remote)
}

const nullSHA = "0000000000000000000000000000000000000000"

func TestCapturePostCheckoutRecordsBranchSwitches(t *testing.T) {
	root, repo := newRepo(t)
	prev := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "switch", "-q", "-c", "feature/login")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "Work")
	next := git(t, repo, "rev-parse", "HEAD")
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

	git(t, repo, "switch", "-q", "--detach")
	evs = capture(t, c, repo, Hook{Name: "post-checkout", Args: []string{next, next, "1"}})
	require.Len(t, evs, 1)
	assert.Empty(t, evs[0].Branch, "detached HEAD")
}

func TestCapturePostCheckoutSkipsOthers(t *testing.T) {
	root, repo := newRepo(t)
	sha := git(t, repo, "rev-parse", "HEAD")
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

func TestCapturePostMerge(t *testing.T) {
	root, repo := newRepo(t)
	git(t, repo, "switch", "-q", "-c", "feature")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "Feature work")
	git(t, repo, "switch", "-q", "main")
	git(t, repo, "merge", "-q", "--no-ff", "-m", "Merge branch 'feature'", "feature")
	sha := git(t, repo, "rev-parse", "HEAD")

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
	old := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "commit", "-q", "--amend", "--allow-empty", "-m", "Amended")
	sha := git(t, repo, "rev-parse", "HEAD")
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
	sha := git(t, repo, "rev-parse", "HEAD")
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

	sha := git(t, repo, "rev-parse", "HEAD")
	t.Setenv("GIT_AUTHOR_EMAIL", "someone@example.com")
	line := "refs/heads/main " + sha + " refs/heads/main " + nullSHA + "\n"
	assert.Empty(t, capture(t, c, repo, Hook{Name: "pre-push", Args: args, Stdin: strings.NewReader(line)}), "other identity")
}

func TestCaptureRedactsSubjectsAndBranches(t *testing.T) {
	root, repo := newRepo(t)
	git(t, repo, "switch", "-q", "-c", "fix/customer-42")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "Fix Customer-42 invoice")
	sha := git(t, repo, "rev-parse", "HEAD")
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
