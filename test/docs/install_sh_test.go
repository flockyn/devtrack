package docs_test

import (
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
	t.Parallel()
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
	t.Parallel()
	for _, version := range []string{"v1.2.3", "1.2.3"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			r := fixtures.NewRelease(t)
			r.Publish(t, "latest", runtime.GOOS, runtime.GOARCH, "latest")
			r.Publish(t, "v1.2.3", runtime.GOOS, runtime.GOARCH, "pinned")

			dir, out, err := runSh(t, r, "DEVTRACK_VERSION="+version)

			require.NoError(t, err, out)
			assert.Equal(t, "pinned", fixtures.ReadFile(t, filepath.Join(dir, "devtrack")))
		})
	}
}

// uname answers -s and -m like the given machine.
func uname(system, machine string) string {
	return `case "$1" in -s) echo ` + system + ` ;; -m) echo ` + machine + ` ;; esac` + "\n"
}

func TestInstallShPicksArchiveForOSAndArch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ system, machine, goos, goarch string }{
		{"Linux", "x86_64", "linux", "amd64"},
		{"Linux", "aarch64", "linux", "arm64"},
		{"Linux", "arm64", "linux", "arm64"},
		{"Darwin", "x86_64", "darwin", "amd64"},
		{"Darwin", "arm64", "darwin", "arm64"},
	} {
		t.Run(tc.system+"_"+tc.machine, func(t *testing.T) {
			t.Parallel()
			r := fixtures.NewRelease(t)
			r.Publish(t, "latest", tc.goos, tc.goarch, "#!/bin/sh\n")

			dir, out, err := runSh(t, r, fixtures.FakeBin(t, map[string]string{"uname": uname(tc.system, tc.machine)}))

			require.NoError(t, err, out)
			assert.Contains(t, r.Requests(), "/latest/download/devtrack_"+tc.goos+"_"+tc.goarch+".tar.gz")
			assert.FileExists(t, filepath.Join(dir, "devtrack"))
		})
	}
}

func TestInstallShAbortsOnBadChecksum(t *testing.T) {
	t.Parallel()
	asset := "devtrack_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	for name, tc := range map[string]struct{ checksums, want string }{
		"wrong":    {strings.Repeat("0", 64) + "  " + asset + "\n", "checksum mismatch"},
		"unlisted": {strings.Repeat("0", 64) + "  devtrack_other.tar.gz\n", "not listed in checksums.txt"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := fixtures.NewRelease(t)
			r.Publish(t, "latest", runtime.GOOS, runtime.GOARCH, "#!/bin/sh\n")
			r.SetChecksums("latest", tc.checksums)

			dir, out, err := runSh(t, r)

			require.Error(t, err)
			assert.Contains(t, out, tc.want)
			assert.NoFileExists(t, filepath.Join(dir, "devtrack"))
		})
	}
}

func TestInstallShUsesSudoOnlyWhenNeeded(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root can write anywhere")
	}
	// The fake sudo logs its call, makes the locked folder writable and runs the command.
	locked, log := t.TempDir(), filepath.Join(t.TempDir(), "sudo.log")
	sudo := fixtures.FakeBin(t, map[string]string{"sudo": `echo "$*" >> "` + log + `"; chmod u+w "` + locked + `"; exec "$@"` + "\n"})

	t.Run("writable", func(t *testing.T) {
		r := fixtures.NewRelease(t)
		r.Publish(t, "latest", runtime.GOOS, runtime.GOARCH, "#!/bin/sh\n")

		dir, out, err := runSh(t, r, sudo)

		require.NoError(t, err, out)
		assert.FileExists(t, filepath.Join(dir, "devtrack"))
		assert.Empty(t, fixtures.ReadFile(t, log), "sudo is not used")
	})

	t.Run("not writable", func(t *testing.T) {
		r := fixtures.NewRelease(t)
		r.Publish(t, "latest", runtime.GOOS, runtime.GOARCH, "#!/bin/sh\n")
		require.NoError(t, os.Chmod(locked, 0o555))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		dir := filepath.Join(locked, "bin")

		_, out, err := runSh(t, r, sudo, "DEVTRACK_INSTALL_DIR="+dir)

		require.NoError(t, err, out)
		assert.FileExists(t, filepath.Join(dir, "devtrack"))
		assert.Contains(t, fixtures.ReadFile(t, log), "install -m 755")
	})
}

func TestInstallShRejectsUnsupportedSystems(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ system, machine, want string }{
		{"Linux", "i686", "unsupported architecture: i686"},
		{"FreeBSD", "x86_64", "unsupported OS: freebsd"},
		{"MINGW64_NT-10.0", "x86_64", "install.ps1"},
	} {
		t.Run(tc.system+"_"+tc.machine, func(t *testing.T) {
			t.Parallel()
			r := fixtures.NewRelease(t)

			dir, out, err := runSh(t, r, fixtures.FakeBin(t, map[string]string{"uname": uname(tc.system, tc.machine)}))

			require.Error(t, err)
			assert.Contains(t, out, tc.want)
			assert.Empty(t, r.Requests(), "nothing is downloaded")
			assert.NoDirExists(t, dir)
		})
	}
}
