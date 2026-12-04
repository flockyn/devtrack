package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/hooks"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/platform/scheduler"
	"github.com/flockyn/devtrack/test/fixtures"
)

// useRoot writes a config with one root and returns the root and the global Git config.
func useRoot(t *testing.T) (root, global string) {
	t.Helper()
	global = fixtures.IsolateGit(t)
	path := useHome(t)
	root = t.TempDir()
	writeConfig(t, path, "version = 1\n[collect]\nroots = ["+strconv.Quote(root)+"]\n")
	return root, global
}

func TestInstallAndUninstall(t *testing.T) {
	root, global := useRoot(t)
	before := []byte("[user]\n\tname = You\n")
	require.NoError(t, os.WriteFile(global, before, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".keep"), nil, 0o644))

	out, err := run(t, "dev", "install")
	require.NoError(t, err)
	assert.Contains(t, out, "Added to "+global+":\n")
	assert.Contains(t, out, "includeIf \"gitdir")
	assert.Contains(t, out, filepath.ToSlash(root)+"/")
	assert.Contains(t, out, "Hooks in ")
	got, err := os.ReadFile(global)
	require.NoError(t, err)
	assert.Contains(t, string(got), "# devtrack:begin")

	out, err = run(t, "dev", "uninstall")
	require.NoError(t, err)
	assert.Contains(t, out, "Removed DevTrack's hooks and its lines in "+global+"\n")
	assert.Contains(t, out, "Kept recorded data in ")
	got, err = os.ReadFile(global)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(got))
}

func TestInstallSchedulesTheDailyRun(t *testing.T) {
	root, _ := useRoot(t)
	writeConfig(t, filepath.Join(os.Getenv("DEVTRACK_HOME"), "config", platform.ConfigFileName), "version = 1\n"+
		"timezone = \"Asia/Jakarta\"\n[collect]\nroots = ["+strconv.Quote(root)+"]\n"+
		"[schedule]\ndays = [\"sat\"]\ntime = \"07:30\"\n")
	s := useScheduler(t)
	binary, err := binaryPath()
	require.NoError(t, err)
	s.EXPECT().Install(mock.Anything, mock.MatchedBy(func(got scheduler.Schedule) bool {
		return assert.ObjectsAreEqual([]string{"sat"}, got.Days) && got.Time == "07:30" &&
			got.Location.String() == "Asia/Jakarta" && got.Binary == binary
	})).Return(nil).Once()

	out, err := run(t, "dev", "install")
	require.NoError(t, err)
	assert.Contains(t, out, "Scheduled devtrack daily with the test scheduler: sat at 07:30 (Asia/Jakarta)\n")
}

func TestInstallWorksWhereSchedulingIsNotSupported(t *testing.T) {
	useRoot(t)
	out, err := run(t, "dev", "install")
	require.NoError(t, err)
	assert.Contains(t, out, "Not scheduled: scheduling is not supported on this system yet; run devtrack daily yourself\n")
}

func TestUninstallRemovesTheSchedule(t *testing.T) {
	useRoot(t)
	s := useScheduler(t)
	s.EXPECT().Remove(mock.Anything).Return(nil).Once()

	out, err := run(t, "dev", "uninstall")
	require.NoError(t, err)
	assert.Contains(t, out, "Removed the daily run from the test scheduler\n")
}

func TestUninstallCanDeleteData(t *testing.T) {
	useRoot(t)
	data := filepath.Join(os.Getenv("DEVTRACK_HOME"), "data")
	require.NoError(t, os.MkdirAll(data, 0o700))

	out, err := run(t, "dev", "uninstall", "--keep-data=false")
	require.NoError(t, err)
	assert.Contains(t, out, "Deleted "+data+"\n")
	assert.NoDirExists(t, data)
}

func TestInstallNeedsRoots(t *testing.T) {
	fixtures.IsolateGit(t)
	writeConfig(t, useHome(t), "version = 1\n")
	_, err := run(t, "dev", "install")
	assert.EqualError(t, err, "collect.roots is empty; add the folders that hold your repositories")
}

func TestInstallNeedsConfig(t *testing.T) {
	fixtures.IsolateGit(t)
	useHome(t)
	_, err := run(t, "dev", "install")
	assert.ErrorContains(t, err, "run \"devtrack init\"")
}

func TestPrintInstallReportsPreviousAndManagers(t *testing.T) {
	var out bytes.Buffer
	in := hooks.Installer{Dir: filepath.FromSlash("/state/git"), GlobalConfig: "/home/you/.gitconfig"}
	err := printInstall(&out, in, hooks.Result{
		Conditions: []string{"gitdir:/src/"},
		Binary:     "/bin/devtrack",
		Previous:   "/home/you/hooks",
		Findings:   []hooks.Finding{{Repo: "/src/web", Manager: hooks.Manager{Name: "husky", Note: "a note"}}},
	})
	require.NoError(t, err)
	assert.Equal(t, "Added to /home/you/.gitconfig:\n"+
		"  includeIf \"gitdir:/src/\"\n"+
		"Hooks in "+filepath.FromSlash("/state/git/hooks")+" call /bin/devtrack\n"+
		"They run the hooks in /home/you/hooks (core.hooksPath before DevTrack) first\n"+
		"husky in /src/web: a note\n", out.String())
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestPrinterKeepsFirstError(t *testing.T) {
	p := &printer{w: failingWriter{}}
	p.printf("a")
	p.printf("b")
	assert.EqualError(t, p.err, "closed")
}

func TestBinaryPathIsAbsolute(t *testing.T) {
	path, err := binaryPath()
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(path), path)
}
