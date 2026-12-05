package e2e_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// stubs are the system commands the scheduler backends run. The test binary
// stands in for them under these names and logs its arguments to stubLogEnv.
var stubs = []string{"systemctl", "launchctl", "schtasks", "crontab"}

const (
	stubLogEnv = "DEVTRACK_E2E_STUB_LOG"
	version    = "0.0.0-e2e"
)

var (
	buildDir string
	build    = sync.OnceValues(buildBinary)
)

func TestMain(m *testing.M) {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	for _, stub := range stubs {
		if name == stub {
			os.Exit(runStub(name, os.Args[1:]))
		}
	}
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

// runStub appends the stubbed command line to the stub log and succeeds.
func runStub(name string, args []string) int {
	f, err := os.OpenFile(os.Getenv(stubLogEnv), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = f.Close() }()
	_, err = fmt.Fprintln(f, name, strings.Join(args, " "))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// buildBinary builds devtrack into a new folder and returns its path.
func buildBinary() (string, error) {
	dir, err := os.MkdirTemp("", "devtrack-e2e-")
	if err != nil {
		return "", err
	}
	buildDir = dir
	bin := filepath.Join(dir, "devtrack"+exe())
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-X main.version="+version, "-o", bin, "github.com/flockyn/devtrack")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build: %w: %s", err, out)
	}
	return bin, nil
}

// exe returns the executable suffix of the running system.
func exe() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// user is someone using the devtrack binary: an isolated home with its own
// Git config, DevTrack folders, a root for repositories and the stubbed
// scheduler commands first on PATH.
type user struct {
	t       *testing.T
	bin     string
	home    string // DEVTRACK_HOME
	root    string // collect.roots
	global  string // global Git config
	stubLog string
}

// newUser builds devtrack once per test run and sets up a user for t.
func newUser(t *testing.T) *user {
	t.Helper()
	bin, err := build()
	require.NoError(t, err)
	// The long form of the temp path: Windows gives it with 8.3 short names, but Git runs hooks in the long one.
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	u := &user{t: t, bin: bin, global: fixtures.IsolateGit(t), home: t.TempDir(), root: root}
	stubDir := t.TempDir()
	self, err := os.Executable()
	require.NoError(t, err)
	for _, name := range stubsFor() {
		copyFile(t, self, filepath.Join(stubDir, name+exe()))
	}
	u.stubLog = filepath.Join(t.TempDir(), "stub.log")
	t.Setenv(stubLogEnv, u.stubLog)
	t.Setenv("GORACE", "atexit_sleep_ms=0") // a stub from a -race build would wait a second on exit
	t.Setenv("DEVTRACK_HOME", u.home)
	t.Setenv("PATH", stubDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return u
}

// stubsFor returns the stubbed commands; each test binary copy is large, so
// only the ones the running system's backends call.
func stubsFor() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{"launchctl"}
	case "windows":
		return []string{"schtasks"}
	}
	return []string{"systemctl", "crontab"}
}

// configure writes the config file: the user's identity and root, the UTC
// zone, and extra.
func (u *user) configure(extra string) {
	u.t.Helper()
	dir := filepath.Join(u.home, "config")
	require.NoError(u.t, os.MkdirAll(dir, 0o700))
	cfg := "version = 1\ntimezone = 'UTC'\nidentities = ['test@example.com']\n" +
		"[collect]\nroots = ['" + u.root + "']\n" + extra
	require.NoError(u.t, os.WriteFile(filepath.Join(dir, "config"), []byte(cfg), 0o600))
}

// run runs devtrack with args in dir and returns its combined output,
// failing the test when it fails.
func (u *user) run(dir string, args ...string) string {
	u.t.Helper()
	cmd := exec.Command(u.bin, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(u.t, err, "devtrack %s: %s", strings.Join(args, " "), out)
	return string(out)
}

// stubbed returns the stubbed command lines run so far.
func (u *user) stubbed() string {
	u.t.Helper()
	return fixtures.ReadFile(u.t, u.stubLog)
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(dst, b, 0o755))
}
