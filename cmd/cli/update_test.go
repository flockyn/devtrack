package cli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/test/fixtures"
)

// useUpdate points devtrack update at a fake release server and at a fake
// installed binary holding content, and returns both.
func useUpdate(t *testing.T, content string) (*fixtures.Release, string) {
	t.Helper()
	useHome(t)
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
	fixtures.Git(t, root, "init", "-q", repo)
	fixtures.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	assert.Equal(t, "hook post-commit\n", fixtures.ReadFile(t, log), "the hook runs the new binary")
}

func TestUpdateSaysWhenUpToDate(t *testing.T) {
	r, exe := useUpdate(t, "current")
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")
	r.Publish(t, "v1.0.0", runtime.GOOS, runtime.GOARCH, "next major")

	out, err := run(t, "0.2.0", "update")

	require.NoError(t, err)
	assert.Equal(t, "devtrack v0.2.0 is the newest v0 release; devtrack update --major also takes a newer major\n", out)
	assert.Equal(t, "current", fixtures.ReadFile(t, exe))

	out, err = run(t, "0.2.0", "update", "--major")

	require.NoError(t, err)
	assert.Equal(t, "Updated devtrack from v0.2.0 to v1.0.0\n", out)
	assert.Equal(t, "next major", fixtures.ReadFile(t, exe))

	out, err = run(t, "1.0.0", "update", "--major")

	require.NoError(t, err)
	assert.Equal(t, "devtrack v1.0.0 is the newest release\n", out)
}

func TestUpdateRestartsTheBotOnTheNewBinary(t *testing.T) {
	r, _ := useUpdate(t, "old")
	writeConfig(t, filepath.Join(os.Getenv("DEVTRACK_HOME"), "config", platform.ConfigFileName),
		"version = 1\n"+telegramConfig)
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")
	s := useService(t)
	binary, err := binaryPath()
	require.NoError(t, err)
	removed := s.EXPECT().Remove(mock.Anything).Return(nil).Once()
	s.EXPECT().Install(mock.Anything, binary).Return(nil).Once().NotBefore(removed)

	out, err := run(t, "0.1.0", "update")

	require.NoError(t, err)
	assert.Equal(t, "Updated devtrack from v0.1.0 to v0.2.0\nRestarted devtrack bot with the test service\n", out)

	out, err = run(t, "0.2.0", "update")

	require.NoError(t, err)
	assert.NotContains(t, out, "devtrack bot", "an up-to-date binary leaves the bot alone")
}

func TestUpdateLeavesTheBotAloneWithoutATelegramOutput(t *testing.T) {
	r, _ := useUpdate(t, "old")
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")
	useService(t) // fails on any Remove or Install call

	out, err := run(t, "0.1.0", "update")

	require.NoError(t, err)
	assert.Equal(t, "Updated devtrack from v0.1.0 to v0.2.0\n", out)
}

func TestUpdatePrintsThePackageManagerCommand(t *testing.T) {
	_, exe := useUpdate(t, "old")
	brew := filepath.Join(filepath.Dir(exe), "Cellar", "devtrack", "0.1.0", "bin", "devtrack")
	require.NoError(t, os.MkdirAll(filepath.Dir(brew), 0o755))
	require.NoError(t, os.WriteFile(brew, []byte("old"), 0o755))
	executable = func() (string, error) { return brew, nil }

	out, err := run(t, "0.1.0", "update")

	require.NoError(t, err)
	assert.Equal(t, "A package manager installed devtrack; update it with: brew upgrade devtrack\n", out)
}

func TestUpdateFlagOnTheRootIsAnAlias(t *testing.T) {
	r, exe := useUpdate(t, "old")
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")

	out, err := run(t, "0.1.0", "--update")

	require.NoError(t, err)
	assert.Equal(t, "Updated devtrack from v0.1.0 to v0.2.0\n", out)
	assert.Equal(t, "new", fixtures.ReadFile(t, exe))
}

func TestStartRemovesTheBinaryMovedAsideOnWindows(t *testing.T) {
	_, exe := useUpdate(t, "new")
	require.NoError(t, os.WriteFile(exe+".old", []byte("old"), 0o755))

	removeOldBinary("linux")
	assert.FileExists(t, exe+".old", "only Windows moves the binary aside")

	removeOldBinary("windows")
	assert.NoFileExists(t, exe+".old")
}
