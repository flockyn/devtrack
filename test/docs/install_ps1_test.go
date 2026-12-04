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

// powershell returns Windows PowerShell on Windows, as most users have it, and pwsh elsewhere.
func powershell(t *testing.T) string {
	t.Helper()
	names := []string{"pwsh"}
	if runtime.GOOS == "windows" {
		names = []string{"powershell", "pwsh"}
	}
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	t.Skip("PowerShell is not installed")
	return ""
}

// runPs1 runs install.ps1 the way "iwr … | iex" does, against the fake release, on an AMD64 machine, installing
// into a new folder that is already on PATH. It returns that folder.
func runPs1(t *testing.T, r *fixtures.Release, env ...string) (dir, out string, err error) {
	t.Helper()
	ps := powershell(t)
	dir = filepath.Join(t.TempDir(), "bin")
	env = append([]string{
		"DEVTRACK_DOWNLOAD_URL=" + r.URL,
		"DEVTRACK_INSTALL_DIR=" + dir,
		"PROCESSOR_ARCHITECTURE=AMD64",
		"PROCESSOR_ARCHITEW6432=",
		// Windows PowerShell can't load the modules of a pwsh that started the tests.
		"PSModulePath=",
		"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}, env...)
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", "Get-Content -Raw install.ps1 | Invoke-Expression")
	cmd.Dir = scripts(t)
	out, err = fixtures.RunInstaller(cmd, env...)
	return dir, out, err
}

func TestInstallPs1InstallsLatestRelease(t *testing.T) {
	t.Parallel()
	r := fixtures.NewRelease(t)
	r.Publish(t, "latest", "windows", "amd64", "latest")

	dir, out, err := runPs1(t, r)

	require.NoError(t, err, out)
	assert.Equal(t, "latest", fixtures.ReadFile(t, filepath.Join(dir, "devtrack.exe")))
	assert.Contains(t, out, "devtrack init")
}

func TestInstallPs1InstallsPinnedVersion(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"v1.2.3", "1.2.3"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			r := fixtures.NewRelease(t)
			r.Publish(t, "latest", "windows", "amd64", "latest")
			r.Publish(t, "v1.2.3", "windows", "amd64", "pinned")

			dir, out, err := runPs1(t, r, "DEVTRACK_VERSION="+version)

			require.NoError(t, err, out)
			assert.Equal(t, "pinned", fixtures.ReadFile(t, filepath.Join(dir, "devtrack.exe")))
		})
	}
}

func TestInstallPs1PicksArchiveForCPU(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ arch, wow64, goarch string }{
		{"AMD64", "", "amd64"},
		{"ARM64", "", "arm64"},
		{"x86", "AMD64", "amd64"},
	} {
		t.Run(tc.arch+"_"+tc.wow64, func(t *testing.T) {
			t.Parallel()
			r := fixtures.NewRelease(t)
			r.Publish(t, "latest", "windows", tc.goarch, tc.goarch)

			dir, out, err := runPs1(t, r, "PROCESSOR_ARCHITECTURE="+tc.arch, "PROCESSOR_ARCHITEW6432="+tc.wow64)

			require.NoError(t, err, out)
			assert.Contains(t, r.Requests(), "/latest/download/devtrack_windows_"+tc.goarch+".zip")
			assert.Equal(t, tc.goarch, fixtures.ReadFile(t, filepath.Join(dir, "devtrack.exe")))
		})
	}
}

func TestInstallPs1AbortsOnBadChecksum(t *testing.T) {
	t.Parallel()
	asset := "devtrack_windows_amd64.zip"
	for name, tc := range map[string]struct{ checksums, want string }{
		"wrong":    {strings.Repeat("0", 64) + "  " + asset + "\n", "checksum mismatch"},
		"unlisted": {strings.Repeat("0", 64) + "  devtrack_other.zip\n", "not listed in checksums.txt"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := fixtures.NewRelease(t)
			r.Publish(t, "latest", "windows", "amd64", "tampered")
			r.SetChecksums("latest", tc.checksums)

			dir, out, err := runPs1(t, r)

			require.Error(t, err)
			assert.Contains(t, out, tc.want)
			assert.NoFileExists(t, filepath.Join(dir, "devtrack.exe"))
		})
	}
}

func TestInstallPs1WarnsWhenGitIsMissing(t *testing.T) {
	t.Parallel()
	git, err := exec.LookPath("git")
	require.NoError(t, err)
	for name, tc := range map[string]struct {
		path string
		warn bool
	}{
		"missing": {"", true},
		"present": {filepath.Dir(git), false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := fixtures.NewRelease(t)
			r.Publish(t, "latest", "windows", "amd64", "latest")
			dir := filepath.Join(t.TempDir(), "bin")

			_, out, err := runPs1(t, r, "DEVTRACK_INSTALL_DIR="+dir, "PATH="+dir+string(os.PathListSeparator)+tc.path)

			require.NoError(t, err, out)
			assert.Equal(t, "latest", fixtures.ReadFile(t, filepath.Join(dir, "devtrack.exe")))
			if tc.warn {
				assert.Contains(t, out, "Git for Windows not found")
			} else {
				assert.NotContains(t, out, "Git for Windows not found")
			}
		})
	}
}

func TestInstallPs1RejectsUnsupportedCPU(t *testing.T) {
	t.Parallel()
	r := fixtures.NewRelease(t)

	dir, out, err := runPs1(t, r, "PROCESSOR_ARCHITECTURE=x86")

	require.Error(t, err)
	assert.Contains(t, out, "unsupported architecture: x86")
	assert.Empty(t, r.Requests(), "nothing is downloaded")
	assert.NoDirExists(t, dir)
}
