package n8n_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// lockDir is where the workflows lock the log repo clone at dir.
func lockDir(dir string) string { return filepath.Join(dir, ".git", "devtrack.lock") }

// shell returns sh, skipping the test when there is none.
func shell(t *testing.T) string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh to run Execute Command with")
	}
	return sh
}

// command returns the shell command the Execute Command node name in w runs
// for item in execution id.
func command(t *testing.T, w workflow, name, id string, item map[string]any, nodes map[string][]map[string]any) *exec.Cmd {
	t.Helper()
	n := w.node(t, name)
	require.Equal(t, "n8n-nodes-base.executeCommand", n.Type, name)
	src, _ := evalIn(t, w, id, n.Parameters["command"].(string), item, nodes).(string)
	require.NotEmpty(t, src, name)
	cmd := exec.Command(shell(t), "-c", src)
	cmd.Stdout, cmd.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
	return cmd
}

// runCommand runs the Execute Command node name in w as command does and
// returns its stdout and stderr, trimmed as n8n does.
func runCommand(t *testing.T, w workflow, name, id string, item map[string]any, nodes map[string][]map[string]any) (string, string, error) {
	t.Helper()
	cmd := command(t, w, name, id, item, nodes)
	err := cmd.Run()
	return output(cmd)[0], output(cmd)[1], err
}

// output returns the trimmed stdout and stderr of cmd.
func output(cmd *exec.Cmd) [2]string {
	return [2]string{
		strings.TrimSpace(cmd.Stdout.(*bytes.Buffer).String()),
		strings.TrimSpace(cmd.Stderr.(*bytes.Buffer).String()),
	}
}

// dailyNodes returns the outputs the daily workflow's lock reads for day in
// the log repo at dir.
func dailyNodes(dir, day string) map[string][]map[string]any {
	nodes := withConfig(dir)
	nodes["Once a day"] = []map[string]any{{"day": day, "fallback": false, "rerun": false}}
	return nodes
}

// clone makes dir a Git clone with a commit of its files, pushed to a bare
// remote it returns.
func clone(t *testing.T, dir string) string {
	t.Helper()
	fixtures.IsolateGit(t)
	remote := t.TempDir()
	fixtures.Git(t, remote, "init", "-q", "--bare", "-b", "main")
	fixtures.Git(t, dir, "init", "-q", "-b", "main")
	writeFile(t, dir, "README.md", []byte("# Work log\n"))
	fixtures.Git(t, dir, "add", "-A")
	fixtures.Git(t, dir, "commit", "-q", "-m", "init")
	fixtures.Git(t, dir, "remote", "add", "origin", remote)
	fixtures.Git(t, dir, "push", "-q", "-u", "origin", "main")
	return remote
}

func TestDailyHoldsTheLockFromThePull(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	assert.Equal(t, []string{"Take lock"}, w.next("Once a day", 0))
	assert.Equal(t, []string{"Pull log repo"}, w.next("Take lock", 0))
	assert.Equal(t, "continueErrorOutput", w.node(t, "Take lock").OnError)
	assert.Equal(t, []string{"Report failure"}, w.next("Take lock", 1))
}

func TestAddHoldsTheLockAroundTheNote(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	assert.Equal(t, "Lock note", w.next("Command", 0)[0])
	assert.Equal(t, []string{"Add note"}, w.next("Lock note", 0))
	assert.Equal(t, "continueErrorOutput", w.node(t, "Lock note").OnError)
}

func TestLockRecordsItsOwner(t *testing.T) {
	dir := t.TempDir()
	clone(t, dir)
	daily := load(t, dailyFile)
	stdout, stderr, err := runCommand(t, daily, "Take lock", "41", nil, dailyNodes(dir, "2026-12-01"))
	require.NoError(t, err, stderr)
	assert.Empty(t, stdout)
	owner, err := os.ReadFile(filepath.Join(lockDir(dir), "owner"))
	require.NoError(t, err)
	assert.Regexp(t, `^DevTrack daily summary, execution 41, day 2026-12-01, since \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\n$`, string(owner))
	assert.Empty(t, fixtures.Git(t, dir, "status", "--porcelain"), "the lock is not in the work tree")

	require.NoError(t, os.RemoveAll(lockDir(dir)))
	tg := load(t, telegramFile)
	note := map[string]any{"command": "add", "arg": "Retro 16:30-17:00", "date": 1796116542}
	_, stderr, err = runCommand(t, tg, "Lock note", "42", note, withConfig(dir))
	require.NoError(t, err, stderr)
	owner, err = os.ReadFile(filepath.Join(lockDir(dir), "owner"))
	require.NoError(t, err)
	assert.Regexp(t, `^DevTrack Telegram, execution 42, day 2026-12-01, since `, string(owner))
}

func TestLockRefusesADirectoryThatIsNotAClone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_, stderr, err := runCommand(t, load(t, dailyFile), "Take lock", "41", nil, dailyNodes(dir, "2026-12-01"))
	require.Error(t, err)
	assert.Contains(t, stderr, "is not a Git clone")
}

// configValue returns the value the Config node of w sets for name.
func configValue(t *testing.T, w workflow, name string) any {
	t.Helper()
	assignments := w.node(t, "Config").Parameters["assignments"].(map[string]any)["assignments"].([]any)
	for _, a := range assignments {
		if a := a.(map[string]any); a["name"] == name {
			return a["value"]
		}
	}
	require.Failf(t, "no Config value", "%s sets no %s", w.Name, name)
	return nil
}

func TestLockIsTriedEveryTenSecondsForFifteenMinutes(t *testing.T) {
	t.Parallel()
	for _, file := range []string{dailyFile, telegramFile} {
		w := load(t, file)
		assert.Equal(t, float64(10), configValue(t, w, "config.lockEvery"), file)
		assert.Equal(t, float64(15*60), configValue(t, w, "config.lockWait"), file)
	}
}

func TestALockedRunWaitsItsTurn(t *testing.T) {
	dir := t.TempDir()
	clone(t, dir)
	w := load(t, dailyFile)
	_, stderr, err := runCommand(t, w, "Take lock", "1", nil, dailyNodes(dir, "2026-12-01"))
	require.NoError(t, err, stderr)

	second := command(t, w, "Take lock", "2", nil, dailyNodes(dir, "2026-12-02"))
	require.NoError(t, second.Start())
	done := make(chan error, 1)
	go func() { done <- second.Wait() }()
	select {
	case err := <-done:
		require.Failf(t, "the second run did not wait", "%v: %v", err, output(second))
	case <-time.After(500 * time.Millisecond):
	}
	assert.FileExists(t, filepath.Join(lockDir(dir), "owner"))
	owner, _ := os.ReadFile(filepath.Join(lockDir(dir), "execution"))
	assert.Equal(t, "1\n", string(owner), "the first run holds the lock")

	require.NoError(t, os.RemoveAll(lockDir(dir)))
	select {
	case err := <-done:
		require.NoError(t, err, output(second))
	case <-time.After(5 * time.Second):
		require.Fail(t, "the second run did not take the free lock")
	}
	owner, _ = os.ReadFile(filepath.Join(lockDir(dir), "execution"))
	assert.Equal(t, "2\n", string(owner))
}

// commandError is the error n8n hands on from an Execute Command node whose
// cmd failed with stderr: Node.js's exec error message.
func commandError(cmd *exec.Cmd, stderr string) map[string]any {
	return map[string]any{"error": "Command failed: " + cmd.Args[2] + "\n" + stderr}
}

func TestARunThatCannotGetTheLockSaysWhoHoldsIt(t *testing.T) {
	dir := t.TempDir()
	clone(t, dir)
	daily := load(t, dailyFile)
	_, stderr, err := runCommand(t, daily, "Take lock", "1", nil, dailyNodes(dir, "2026-12-01"))
	require.NoError(t, err, stderr)
	owner, err := os.ReadFile(filepath.Join(lockDir(dir), "owner"))
	require.NoError(t, err)
	head := fixtures.Git(t, dir, "rev-parse", "HEAD")

	nodes := dailyNodes(dir, "2026-12-02")
	nodes["Config"][0]["config"].(map[string]any)["lockWait"] = 1
	cmd := command(t, daily, "Take lock", "2", nil, nodes)
	require.Error(t, cmd.Run())
	stderr = output(cmd)[1]
	held := "The log repo is locked by " + strings.TrimSpace(string(owner)) + "."
	assert.Equal(t, held, stderr)
	assert.Equal(t, []string{"Report failure"}, daily.next("Take lock", 1))
	fail := daily.node(t, "Report failure")
	text, _ := evalExpr(t, fail.Parameters["text"].(string), commandError(cmd, stderr), nodes).(string)
	telegramHTML(t, fail, text)
	assert.Equal(t, "❌ <b>Summary failed</b> · Wednesday, Dec 02\n"+held, text)

	assert.Equal(t, head, fixtures.Git(t, dir, "rev-parse", "HEAD"), "nothing committed")
	assert.Empty(t, fixtures.Git(t, dir, "status", "--porcelain"), "nothing written")
	after, err := os.ReadFile(filepath.Join(lockDir(dir), "owner"))
	require.NoError(t, err)
	assert.Equal(t, string(owner), string(after), "the lock stays with its holder")

	tg := load(t, telegramFile)
	cfg := withConfig(dir)
	cfg["Config"][0]["config"].(map[string]any)["lockWait"] = 1
	note := map[string]any{"command": "add", "arg": "Retro 16:30-17:00", "date": 1796116542}
	cmd = command(t, tg, "Lock note", "3", note, cfg)
	require.Error(t, cmd.Run())
	assert.Equal(t, []string{"Reply locked"}, tg.next("Lock note", 1))
	reply := tg.node(t, "Reply locked")
	text, _ = evalExpr(t, reply.Parameters["text"].(string), commandError(cmd, output(cmd)[1]), cfg).(string)
	assert.Equal(t, "Failed: "+held, telegramText(t, reply, text))
	assert.NoDirExists(t, filepath.Join(dir, "events"), "the note is not written")
}
