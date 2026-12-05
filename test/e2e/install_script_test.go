package e2e_test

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

// realReleaseEnv set to "true" makes the install scripts fetch the latest
// release from GitHub instead of a fake release of the binary built here.
const realReleaseEnv = "DEVTRACK_E2E_REAL_RELEASE"

func TestInstallScriptInstallsAWorkingBinary(t *testing.T) {
	bin, err := build()
	require.NoError(t, err)
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	dir := filepath.Join(t.TempDir(), "bin")
	env := []string{"DEVTRACK_INSTALL_DIR=" + dir}
	want := "devtrack version " + version
	if os.Getenv(realReleaseEnv) == "true" {
		want = "devtrack version "
	} else {
		r := fixtures.NewRelease(t)
		r.PublishBuild(t, "latest", runtime.GOOS, runtime.GOARCH, bin, repo)
		env = append(env, "DEVTRACK_DOWNLOAD_URL="+r.URL)
	}

	cmd := exec.Command("bash", "install.sh")
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "Get-Content -Raw install.ps1 | Invoke-Expression")
		// Already on PATH, so the script leaves the user's PATH alone.
		env = append(env, "PROCESSOR_ARCHITECTURE=AMD64", "PROCESSOR_ARCHITEW6432=", "PSModulePath=",
			"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	cmd.Dir = filepath.Join(repo, "docs")
	out, err := fixtures.RunInstaller(cmd, env...)
	require.NoError(t, err, out)

	got, err := exec.Command(filepath.Join(dir, "devtrack"+exe()), "--version").CombinedOutput()
	require.NoError(t, err, string(got))
	assert.Contains(t, string(got), want)
}
