package update

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// installed writes a fake installed binary and returns its path.
func installed(t *testing.T, content string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "devtrack")
	require.NoError(t, os.WriteFile(exe, []byte(content), 0o755))
	return exe
}

// updater returns an Updater for exe at version current against the fake server.
func updater(r *fixtures.Release, exe, current string) Updater {
	return Updater{API: r.URL, Current: current, Exe: exe, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
}

func TestRunReplacesTheBinaryWithTheNewestInTheMajor(t *testing.T) {
	r := fixtures.NewRelease(t)
	r.Publish(t, "v0.1.0", runtime.GOOS, runtime.GOARCH, "old")
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")
	r.Publish(t, "v1.0.0", runtime.GOOS, runtime.GOARCH, "next major")
	exe := installed(t, "old")

	res, err := updater(r, exe, "0.1.0").Run(context.Background())

	require.NoError(t, err)
	assert.Equal(t, Result{From: "v0.1.0", To: "v0.2.0"}, res)
	assert.Equal(t, "new", fixtures.ReadFile(t, exe))
	entries, err := os.ReadDir(filepath.Dir(exe))
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	want := []string{"devtrack"}
	if runtime.GOOS == "windows" {
		want = append(want, "devtrack.old") // the running binary, moved aside until the next start
	}
	assert.Equal(t, want, names, "no temporary file is left")
	if runtime.GOOS != "windows" {
		info, err := os.Stat(exe)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())
	}
}

func TestRunKeepsTheBinaryOnBadChecksum(t *testing.T) {
	asset := assetName(runtime.GOOS, runtime.GOARCH)
	for name, tc := range map[string]struct{ checksums, want string }{
		"wrong":    {strings.Repeat("0", 64) + "  " + asset + "\n", "checksum mismatch for " + asset},
		"unlisted": {strings.Repeat("0", 64) + "  devtrack_other.tar.gz\n", asset + " is not listed in checksums.txt"},
	} {
		t.Run(name, func(t *testing.T) {
			r := fixtures.NewRelease(t)
			r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")
			r.SetChecksums("v0.2.0", tc.checksums)
			exe := installed(t, "old")

			_, err := updater(r, exe, "0.1.0").Run(context.Background())

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
			assert.Equal(t, "old", fixtures.ReadFile(t, exe))
		})
	}
}

func TestRunLeavesTheNewestAlone(t *testing.T) {
	r := fixtures.NewRelease(t)
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")
	exe := installed(t, "current")

	res, err := updater(r, exe, "0.2.0").Run(context.Background())

	require.NoError(t, err)
	assert.Equal(t, Result{From: "v0.2.0", To: "v0.2.0"}, res)
	assert.Equal(t, "current", fixtures.ReadFile(t, exe))
	assert.Equal(t, []string{"/releases"}, r.Requests(), "nothing is downloaded")
}

func TestRunSendsTheToken(t *testing.T) {
	r := fixtures.NewRelease(t)
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")
	u := updater(r, installed(t, "old"), "0.1.0")
	u.Token = "secret"

	_, err := u.Run(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "Bearer secret", r.Auth())
}

func TestRunOnWindowsMovesTheRunningBinaryAside(t *testing.T) {
	r := fixtures.NewRelease(t)
	r.Publish(t, "v0.2.0", "windows", "amd64", "new")
	exe := filepath.Join(t.TempDir(), "devtrack.exe")
	require.NoError(t, os.WriteFile(exe, []byte("old"), 0o755))
	u := updater(r, exe, "0.1.0")
	u.GOOS, u.GOARCH = "windows", "amd64"

	_, err := u.Run(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "new", fixtures.ReadFile(t, exe))
	assert.Equal(t, "old", fixtures.ReadFile(t, exe+".old"), "Windows cannot replace a running binary")

	RemoveOld(exe)
	assert.NoFileExists(t, exe+".old")
}

func TestRunRemovesTheOldBinary(t *testing.T) {
	r := fixtures.NewRelease(t)
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")
	exe := installed(t, "current")
	require.NoError(t, os.WriteFile(exe+".old", []byte("old"), 0o755))

	_, err := updater(r, exe, "0.2.0").Run(context.Background())

	require.NoError(t, err)
	assert.NoFileExists(t, exe+".old")
}
