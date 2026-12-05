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

func TestManager(t *testing.T) {
	for exe, want := range map[string]string{
		"/opt/homebrew/Cellar/devtrack/0.2.0/bin/devtrack":              "brew upgrade devtrack",
		"/usr/local/Cellar/devtrack/0.2.0/bin/devtrack":                 "brew upgrade devtrack",
		"/home/linuxbrew/.linuxbrew/Cellar/devtrack/0.2.0/bin/devtrack": "brew upgrade devtrack",
		"/opt/homebrew/Caskroom/devtrack/0.2.0/devtrack":                "brew upgrade devtrack",
		"/home/linuxbrew/.linuxbrew/Caskroom/devtrack/0.2.0/devtrack":   "brew upgrade devtrack",
		`C:\Users\me\scoop\apps\devtrack\current\devtrack.exe`:          "scoop update devtrack",
		`D:\Scoop\Apps\devtrack\0.2.0\devtrack.exe`:                     "scoop update devtrack",
		"/usr/bin/devtrack":                                        "sudo apt install --only-upgrade devtrack, or sudo dnf upgrade devtrack",
		"/usr/local/bin/devtrack":                                  "",
		"/home/me/.local/bin/devtrack":                             "",
		`C:\Users\me\AppData\Local\Programs\devtrack\devtrack.exe`: "",
	} {
		assert.Equal(t, want, Manager(exe), exe)
	}
}

func TestRunLeavesPackageManagerInstallsAlone(t *testing.T) {
	r := fixtures.NewRelease(t)
	r.Publish(t, "v0.2.0", runtime.GOOS, runtime.GOARCH, "new")
	exe := filepath.Join(t.TempDir(), "Cellar", "devtrack", "0.1.0", "bin", "devtrack")
	require.NoError(t, os.MkdirAll(filepath.Dir(exe), 0o755))
	require.NoError(t, os.WriteFile(exe, []byte("old"), 0o755))

	res, err := updater(r, exe, "0.1.0").Run(context.Background())

	require.NoError(t, err)
	assert.Equal(t, Result{From: "v0.1.0", Manager: "brew upgrade devtrack"}, res)
	assert.Equal(t, "old", fixtures.ReadFile(t, exe))
	assert.Empty(t, r.Requests())
}
