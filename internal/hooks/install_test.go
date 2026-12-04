package hooks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// env is an isolated setup: a global Git config, a root and a fake devtrack
// binary that logs each call, with its standard input for pre-push.
type env struct {
	in     Installer
	root   string
	binary string
	log    string
}

func newEnv(t *testing.T, global string) env {
	t.Helper()
	base := realDir(t, t.TempDir())
	e := env{
		in: Installer{
			Dir:          filepath.Join(base, "state", "git"),
			GlobalConfig: global,
			Home:         base,
			FoldCase:     runtime.GOOS == "darwin" || runtime.GOOS == "windows",
		},
		root:   filepath.Join(base, "root"),
		binary: filepath.Join(base, "bin", "devtrack"),
		log:    filepath.Join(base, "calls.log"),
	}
	require.NoError(t, os.MkdirAll(e.root, 0o755))
	writeScript(t, e.binary, "printf '%s\\n' \"$*\" >> '"+filepath.ToSlash(e.log)+"'\n"+
		"if [ \"$2\" = pre-push ]; then cat >> '"+filepath.ToSlash(e.log)+"'; fi\n")
	return e
}

// realDir resolves symbolic links and, on Windows, short names, as Git does.
func realDir(t *testing.T, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	return real
}

func writeScript(t *testing.T, path, body string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755))
}

func (e env) install(t *testing.T) Result {
	t.Helper()
	res, err := e.in.Install(context.Background(), []string{e.root}, e.binary)
	require.NoError(t, err)
	return res
}

func (e env) calls(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(e.log)
	if os.IsNotExist(err) {
		return ""
	}
	require.NoError(t, err)
	return string(b)
}

func git(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, err := git(t, dir, args...)
	require.NoError(t, err, out)
}

func newRepo(t *testing.T, dir string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	mustGit(t, dir, "init", "-q")
	return dir
}

func TestInstallRecordsOnlyInsideRoots(t *testing.T) {
	e := newEnv(t, fixtures.IsolateGit(t))
	e.install(t)

	inside := newRepo(t, filepath.Join(e.root, "app"))
	mustGit(t, inside, "commit", "-q", "--allow-empty", "-m", "first")
	assert.Equal(t, "hook post-commit\n", e.calls(t))

	outside := newRepo(t, filepath.Join(realDir(t, t.TempDir()), "other"))
	mustGit(t, outside, "commit", "-q", "--allow-empty", "-m", "first")
	assert.Equal(t, "hook post-commit\n", e.calls(t), "nothing runs outside the roots")
}

func TestInstallKeepsRepositoryHooks(t *testing.T) {
	e := newEnv(t, fixtures.IsolateGit(t))
	e.install(t)
	repo := newRepo(t, filepath.Join(e.root, "app"))
	marker := filepath.Join(repo, "own-post-commit")
	writeScript(t, filepath.Join(repo, ".git", "hooks", "post-commit"), "touch own-post-commit\n")
	writeScript(t, filepath.Join(repo, ".git", "hooks", "pre-commit"), "echo blocked >&2\nexit 1\n")

	out, err := git(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	require.Error(t, err, "the repository's failing pre-commit blocks the commit")
	assert.Contains(t, out, "blocked")
	assert.Empty(t, e.calls(t))

	require.NoError(t, os.Remove(filepath.Join(repo, ".git", "hooks", "pre-commit")))
	mustGit(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	assert.FileExists(t, marker, "the repository's post-commit still runs")
	assert.Equal(t, "hook post-commit\n", e.calls(t))
}

func TestInstallPassesStdinToBothHooks(t *testing.T) {
	e := newEnv(t, fixtures.IsolateGit(t))
	e.install(t)
	remote := filepath.Join(realDir(t, t.TempDir()), "remote.git")
	mustGit(t, filepath.Dir(remote), "init", "-q", "--bare", remote)
	repo := newRepo(t, filepath.Join(e.root, "app"))
	writeScript(t, filepath.Join(repo, ".git", "hooks", "pre-push"), "cat > own-pre-push\n")
	mustGit(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	mustGit(t, repo, "push", "-q", remote, "HEAD:refs/heads/main")

	own, err := os.ReadFile(filepath.Join(repo, "own-pre-push"))
	require.NoError(t, err)
	assert.Contains(t, string(own), " refs/heads/main ")
	calls := e.calls(t)
	assert.True(t, strings.HasPrefix(calls, "hook post-commit\nhook pre-push "), calls)
	assert.True(t, strings.HasSuffix(calls, "\n"+string(own)), "devtrack gets the same input: %q", calls)
}

func TestInstallPassesThroughToPreviousHooksPath(t *testing.T) {
	global := fixtures.IsolateGit(t)
	e := newEnv(t, global)
	previous := filepath.Join(e.in.Home, "global-hooks")
	writeScript(t, filepath.Join(previous, "pre-commit"), "echo global >&2\nexit 1\n")
	require.NoError(t, os.WriteFile(global, []byte("[core]\n\thooksPath = "+quoteValue(filepath.ToSlash(previous))+"\n"), 0o644))

	res := e.install(t)
	assert.Equal(t, filepath.ToSlash(previous), res.Previous)
	repo := newRepo(t, filepath.Join(e.root, "app"))
	out, err := git(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	require.Error(t, err)
	assert.Contains(t, out, "global")

	again := e.install(t)
	assert.Equal(t, res.Previous, again.Previous, "DevTrack's own hooksPath is never taken as the previous one")
}

func TestUninstallRestoresGlobalConfig(t *testing.T) {
	for name, before := range map[string]*string{
		"missing":             nil,
		"trailing newline":    ptr("[user]\n\tname = You\n"),
		"no trailing newline": ptr("[user]\n\tname = You"),
		"CRLF":                ptr("[user]\r\n\tname = You\r\n"),
	} {
		t.Run(name, func(t *testing.T) {
			global := fixtures.IsolateGit(t)
			if before != nil {
				require.NoError(t, os.WriteFile(global, []byte(*before), 0o644))
			}
			e := newEnv(t, global)
			e.install(t)
			e.install(t)
			require.NoError(t, e.in.Uninstall())

			if before == nil {
				assert.NoFileExists(t, global)
			} else {
				got, err := os.ReadFile(global)
				require.NoError(t, err)
				assert.Equal(t, *before, string(got), "byte-identical")
			}
			assert.NoDirExists(t, e.in.Dir)
			assert.NoDirExists(t, filepath.Dir(e.in.Dir), "the emptied state directory goes too")
			require.NoError(t, e.in.Uninstall(), "uninstalling again is a no-op")
		})
	}
}

func TestInstallIsIdempotentAndFollowsMovedBinary(t *testing.T) {
	global := fixtures.IsolateGit(t)
	e := newEnv(t, global)
	e.install(t)
	first, err := os.ReadFile(global)
	require.NoError(t, err)
	e.install(t)
	second, err := os.ReadFile(global)
	require.NoError(t, err)
	assert.Equal(t, string(first), string(second))

	moved := filepath.Join(filepath.Dir(e.binary), "moved", "devtrack")
	require.NoError(t, os.MkdirAll(filepath.Dir(moved), 0o755))
	require.NoError(t, os.Rename(e.binary, moved))
	e.binary = moved
	e.install(t)
	shim, err := os.ReadFile(filepath.Join(e.in.HooksDir(), "post-commit"))
	require.NoError(t, err)
	assert.Contains(t, string(shim), "devtrack="+shellQuote(filepath.ToSlash(moved))+"\n")

	repo := newRepo(t, filepath.Join(e.root, "app"))
	mustGit(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	assert.Equal(t, "hook post-commit\n", e.calls(t))
}

func TestInstallWritesEveryShim(t *testing.T) {
	e := newEnv(t, fixtures.IsolateGit(t))
	require.NoError(t, os.MkdirAll(e.in.HooksDir(), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(e.in.HooksDir(), "stale"), nil, 0o644))
	e.install(t)

	entries, err := os.ReadDir(e.in.HooksDir())
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	assert.ElementsMatch(t, Names, names)
	include, err := os.ReadFile(e.in.IncludeFile())
	require.NoError(t, err)
	assert.Contains(t, string(include), "\thooksPath = "+quoteValue(filepath.ToSlash(e.in.HooksDir()))+"\n")
}

func TestInstallReportsHookManagers(t *testing.T) {
	e := newEnv(t, fixtures.IsolateGit(t))
	repo := newRepo(t, filepath.Join(e.root, "app"))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".pre-commit-config.yaml"), nil, 0o644))

	res := e.install(t)
	require.Len(t, res.Findings, 1)
	assert.Equal(t, repo, res.Findings[0].Repo)
	assert.Equal(t, "pre-commit", res.Findings[0].Manager.Name)
}

func TestFindManagersUnderRoots(t *testing.T) {
	e := newEnv(t, fixtures.IsolateGit(t))
	repo := newRepo(t, filepath.Join(e.root, "app"))
	require.NoError(t, os.Mkdir(filepath.Join(repo, ".husky"), 0o755))

	found := e.in.FindManagers([]string{e.root, "relative"})
	require.Len(t, found, 1)
	assert.Equal(t, repo, found[0].Repo)
	assert.Equal(t, "husky", found[0].Manager.Name)
}

func TestInstallErrors(t *testing.T) {
	e := newEnv(t, fixtures.IsolateGit(t))
	_, err := e.in.Install(context.Background(), nil, e.binary)
	require.ErrorIs(t, err, ErrNoRoots)

	_, err = e.in.Install(context.Background(), []string{"relative"}, e.binary)
	require.ErrorContains(t, err, "not an absolute path")

	require.NoError(t, os.WriteFile(e.in.GlobalConfig, []byte("# devtrack:begin\n"), 0o644))
	_, err = e.in.Install(context.Background(), []string{e.root}, e.binary)
	require.ErrorContains(t, err, "# devtrack:end")
	require.Error(t, e.in.Uninstall())
}

func TestMissingListsRootsWithoutIncludeIf(t *testing.T) {
	e := newEnv(t, fixtures.IsolateGit(t))
	roots := []string{e.root, filepath.Join(filepath.Dir(e.root), "other")}
	want, err := Conditions(roots, e.in.Home, e.in.FoldCase)
	require.NoError(t, err)

	missing, err := e.in.Missing(roots)
	require.NoError(t, err)
	assert.Equal(t, want, missing, "nothing is installed yet")

	e.install(t)
	missing, err = e.in.Missing(roots)
	require.NoError(t, err)
	assert.Equal(t, want[1:], missing)

	require.NoError(t, os.WriteFile(e.in.GlobalConfig, []byte("# devtrack:begin\n"), 0o644))
	_, err = e.in.Missing(roots)
	assert.ErrorContains(t, err, "without \"# devtrack:end\"")
}

func TestShimBinaryReturnsTheBinaryTheShimsCall(t *testing.T) {
	e := newEnv(t, fixtures.IsolateGit(t))
	_, err := e.in.ShimBinary()
	require.ErrorIs(t, err, ErrNotInstalled)

	e.install(t)
	got, err := e.in.ShimBinary()
	require.NoError(t, err)
	assert.Equal(t, filepath.ToSlash(e.binary), got)

	quoted := filepath.Join(filepath.Dir(e.binary), "it's", "devtrack")
	_, err = e.in.Install(context.Background(), []string{e.root}, quoted)
	require.NoError(t, err)
	got, err = e.in.ShimBinary()
	require.NoError(t, err)
	assert.Equal(t, filepath.ToSlash(quoted), got)

	require.NoError(t, os.WriteFile(filepath.Join(e.in.HooksDir(), "post-commit"), []byte("#!/bin/sh\n"), 0o755))
	_, err = e.in.ShimBinary()
	assert.ErrorContains(t, err, "post-commit")
}

func TestPreviousHooksPathExpandsHome(t *testing.T) {
	global := fixtures.IsolateGit(t)
	e := newEnv(t, global)
	require.NoError(t, os.WriteFile(global, []byte("[core]\n\thooksPath = ~/hooks\n"), 0o644))
	got, err := e.in.previousHooksPath(context.Background())
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(e.in.Home, "hooks"), got)
}

func ptr(s string) *string { return &s }
