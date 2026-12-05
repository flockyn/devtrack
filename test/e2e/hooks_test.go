package e2e_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// work makes a repository in the user's root with origin
// at remote, commits on branch and pushes it, and returns the repository.
func (u *user) work(remote, branch, subject string) string {
	u.t.Helper()
	repo := filepath.Join(u.root, "app")
	require.NoError(u.t, os.MkdirAll(repo, 0o755))
	fixtures.Git(u.t, repo, "init", "-q", "-b", branch)
	fixtures.Git(u.t, repo, "remote", "add", "origin", remote)
	require.NoError(u.t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("# App\r\n"), 0o644))
	fixtures.Git(u.t, repo, "add", "README.md")
	fixtures.Git(u.t, repo, "commit", "-q", "-m", subject)
	fixtures.Git(u.t, repo, "push", "-q", "origin", branch)
	return repo
}

func TestHooksRecordTheCommitAndThePush(t *testing.T) {
	u := newUser(t)
	u.configure("")
	gitlab := fixtures.NewGitLabHost(t)
	u.run(u.root, "install")

	repo := u.work(gitlab.Repo(t, "group/sub/app"), "fix/typo", "Fix typo in README")

	out := u.run(repo, "list")
	assert.Contains(t, out, "Fix typo in README")
	assert.Contains(t, out, "fix/typo")
	assert.Empty(t, fixtures.ReadFile(t, filepath.Join(u.home, "state", "hook.log")), "no hook errors")
}
