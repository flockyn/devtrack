package update

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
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
	assert.Len(t, entries, 1, "no temporary file is left")
	if runtime.GOOS != "windows" {
		info, err := os.Stat(exe)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())
	}
}
