package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// useUpdate points devtrack update at a fake release server and at a fake
// installed binary holding content, and returns both.
func useUpdate(t *testing.T, content string) (*fixtures.Release, string) {
	t.Helper()
	r := fixtures.NewRelease(t)
	t.Setenv(updateURLEnv, r.URL)
	t.Setenv("GITHUB_TOKEN", "")
	exe := filepath.Join(t.TempDir(), "devtrack")
	require.NoError(t, os.WriteFile(exe, []byte(content), 0o755))
	old := executable
	executable = func() (string, error) { return exe, nil }
	t.Cleanup(func() { executable = old })
	return r, exe
}

func TestUpdateReplacesTheBinaryAndKeepsHooksWorking(t *testing.T) {
	fixtures.IsolateGit(t)
	useHome(t)
	r, exe := useUpdate(t, "#!/bin/sh\nexit 1\n")
	log := filepath.Join(t.TempDir(), "calls.log")
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '"+filepath.ToSlash(log)+"'\n")
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	in, _, err := newInstaller()
	require.NoError(t, err)
	_, err = in.Install(context.Background(), []string{root}, exe)
	require.NoError(t, err)

	out, err := run(t, "0.1.0", "update")

	require.NoError(t, err)
	assert.Equal(t, "Updated devtrack from v0.1.0 to v0.2.0\n", out)
	called, err := in.ShimBinary()
	require.NoError(t, err)
	assert.Equal(t, filepath.ToSlash(exe), called, "the hooks still call the same path")
	repo := filepath.Join(root, "app")
	for _, args := range [][]string{{"init", "-q", repo}, {"-C", repo, "commit", "-q", "--allow-empty", "-m", "first"}} {
		gitOut, err := exec.Command("git", args...).CombinedOutput()
		require.NoError(t, err, string(gitOut))
	}
	assert.Equal(t, "hook post-commit\n", fixtures.ReadFile(t, log), "the hook runs the new binary")
}
