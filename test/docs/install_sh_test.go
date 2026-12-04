package docs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// scripts returns the absolute path of the folder holding the install scripts.
func scripts(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "docs"))
	require.NoError(t, err)
	return dir
}

// runSh runs install.sh against the fake release, installing into a new folder, and returns that folder.
func runSh(t *testing.T, r *fixtures.Release, env ...string) (dir, out string, err error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for Linux and macOS")
	}
	dir = filepath.Join(t.TempDir(), "bin")
	env = append([]string{"DEVTRACK_DOWNLOAD_URL=" + r.URL, "DEVTRACK_INSTALL_DIR=" + dir}, env...)
	cmd := exec.Command("bash", "install.sh")
	cmd.Dir = scripts(t)
	out, err = fixtures.RunInstaller(cmd, env...)
	return dir, out, err
}

func TestInstallShInstallsLatestRelease(t *testing.T) {
	r := fixtures.NewRelease(t)
	r.Publish(t, "latest", runtime.GOOS, runtime.GOARCH, "#!/bin/sh\necho devtrack latest\n")

	dir, out, err := runSh(t, r)

	require.NoError(t, err, out)
	assert.Equal(t, "#!/bin/sh\necho devtrack latest\n", fixtures.ReadFile(t, filepath.Join(dir, "devtrack")))
	info, err := os.Stat(filepath.Join(dir, "devtrack"))
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&0o111, "devtrack is executable")
	assert.Contains(t, out, "devtrack latest")
	assert.Contains(t, out, "devtrack init")
}

func TestInstallShInstallsPinnedVersion(t *testing.T) {
	for _, version := range []string{"v1.2.3", "1.2.3"} {
		t.Run(version, func(t *testing.T) {
			r := fixtures.NewRelease(t)
			r.Publish(t, "latest", runtime.GOOS, runtime.GOARCH, "latest")
			r.Publish(t, "v1.2.3", runtime.GOOS, runtime.GOARCH, "pinned")

			dir, out, err := runSh(t, r, "DEVTRACK_VERSION="+version)

			require.NoError(t, err, out)
			assert.Equal(t, "pinned", fixtures.ReadFile(t, filepath.Join(dir, "devtrack")))
		})
	}
}
