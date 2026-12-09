package n8n_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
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
	o := output(cmd)
	return o[0], o[1], err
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
func dailyNodes(dir, day string) map[string][]map[string]any { return loadDay(dir, day).Nodes }

// shortWait makes the lock in nodes give up at its first try.
func shortWait(nodes map[string][]map[string]any) map[string][]map[string]any {
	return waitFor(nodes, 0)
}

// waitFor makes the lock in nodes give up after wait seconds.
func waitFor(nodes map[string][]map[string]any, wait float64) map[string][]map[string]any {
	nodes["Config"][0]["config"].(map[string]any)["lockWait"] = wait
	return nodes
}

// guardDir is where a run guards its takeover of a stale lock in dir.
func guardDir(dir string) string { return lockDir(dir) + ".takeover" }

// slowCat gives cmd's shell a cat function that stalls after it reads a
// lock's since file until gate opens.
// A function, as Git for Windows' sh puts its own cat first on PATH.
func slowCat(t *testing.T, cmd *exec.Cmd, gate string) {
	t.Helper()
	cmd.Args[2] = string(fixtures.N8nFile(t, "slowcat.sh")) + cmd.Args[2]
	cmd.Env = append(os.Environ(), "CAT_GATE="+filepath.ToSlash(gate))
}

// sinceReads returns how many since files the slow cats of gate have read.
func sinceReads(gate string) int {
	reads, _ := filepath.Glob(filepath.Join(gate, "read.*"))
	return len(reads)
}

// openGate lets the slow cats of gate go on.
func openGate(t *testing.T, gate string) { writeFile(t, gate, "open", nil) }

// lockFile returns the file name of the lock in the clone at dir.
func lockFile(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(lockDir(dir), name))
	require.NoError(t, err)
	return string(b)
}

// addRetro is the Command node's output for an /add in the tests.
var addRetro = map[string]any{"command": "add", "arg": "Retro 16:30-17:00", "date": 1796116542}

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

// emptyClone returns a log repo clone with no events.
func emptyClone(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	clone(t, dir)
	return dir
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
	dir := emptyClone(t)
	daily := load(t, dailyFile)
	stdout, stderr, err := runCommand(t, daily, "Take lock", "41", nil, dailyNodes(dir, "2026-12-01"))
	require.NoError(t, err, stderr)
	assert.Empty(t, stdout)
	assert.Regexp(t, `^DevTrack daily summary, execution 41, day 2026-12-01, since \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\n$`, lockFile(t, dir, "owner"))
	assert.Empty(t, fixtures.Git(t, dir, "status", "--porcelain"), "the lock is not in the work tree")

	require.NoError(t, os.RemoveAll(lockDir(dir)))
	tg := load(t, telegramFile)
	_, stderr, err = runCommand(t, tg, "Lock note", "42", addRetro, withConfig(dir))
	require.NoError(t, err, stderr)
	assert.Regexp(t, `^DevTrack Telegram, execution 42, day 2026-12-01, since `, lockFile(t, dir, "owner"))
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

func TestLockIsTriedEveryTenSecondsForTwentyFiveMinutes(t *testing.T) {
	t.Parallel()
	for _, file := range []string{dailyFile, telegramFile} {
		w := load(t, file)
		assert.Equal(t, float64(10), configValue(t, w, "config.lockEvery"), file)
		assert.Equal(t, float64(25*60), configValue(t, w, "config.lockWait"), file)
	}
}

func TestARunAfterACrashWaitsForTheLockToGoStale(t *testing.T) {
	// A run that crashed just after it took the lock; the next run waits
	// until the lock is stale instead of timing out. Config's limits, scaled.
	w := load(t, dailyFile)
	scale := func(name string) float64 { return configValue(t, w, "config."+name).(float64) / 300 }
	dir := emptyClone(t)
	staleLock(t, dir, 0)
	nodes := dailyNodes(dir, "2026-12-07")
	cfg := nodes["Config"][0]["config"].(map[string]any)
	cfg["lockEvery"], cfg["lockWait"], cfg["lockStale"] = 0.2, scale("lockWait"), scale("lockStale")
	stdout, stderr, err := runCommand(t, w, "Take lock", "1", nil, nodes)
	require.NoError(t, err, stderr)
	assert.Equal(t, "Took over a stale lock of "+staleOwner+".", stdout)
	assert.Equal(t, "1\n", lockFile(t, dir, "execution"))
}

func TestALockedRunWaitsItsTurn(t *testing.T) {
	dir := emptyClone(t)
	w := load(t, dailyFile)
	_, stderr, err := runCommand(t, w, "Take lock", "1", nil, dailyNodes(dir, "2026-12-01"))
	require.NoError(t, err, stderr)

	second := command(t, w, "Take lock", "2", nil, dailyNodes(dir, "2026-12-02"))
	done := background(t, second)
	waiting(t, done, second)
	assert.Equal(t, "1\n", lockFile(t, dir, "execution"), "the first run holds the lock")

	require.NoError(t, os.RemoveAll(lockDir(dir)))
	finished(t, done, second)
	assert.Equal(t, "2\n", lockFile(t, dir, "execution"))
}

// commandError is the error n8n hands on from an Execute Command node whose
// cmd failed with stderr: Node.js's exec error message.
func commandError(cmd *exec.Cmd, stderr string) map[string]any {
	return map[string]any{"error": "Command failed: " + cmd.Args[2] + "\n" + stderr}
}

// heldLock returns a log repo clone whose lock another daily run holds, and
// the message that names it.
func heldLock(t *testing.T) (string, string) {
	t.Helper()
	dir := emptyClone(t)
	_, stderr, err := runCommand(t, load(t, dailyFile), "Take lock", "1", nil, dailyNodes(dir, "2026-12-01"))
	require.NoError(t, err, stderr)
	return dir, "The log repo is locked by " + strings.TrimSpace(lockFile(t, dir, "owner")) + "."
}

func TestADailyRunThatCannotGetTheLockSaysWhoHoldsIt(t *testing.T) {
	dir, held := heldLock(t)
	owner, head := lockFile(t, dir, "owner"), fixtures.Git(t, dir, "rev-parse", "HEAD")
	daily := load(t, dailyFile)
	nodes := shortWait(dailyNodes(dir, "2026-12-02"))
	cmd := command(t, daily, "Take lock", "2", nil, nodes)
	require.Error(t, cmd.Run())
	stderr := output(cmd)[1]
	assert.Equal(t, held, stderr)
	assert.Equal(t, []string{"Report failure"}, daily.next("Take lock", 1))
	fail := daily.node(t, "Report failure")
	text, _ := evalExpr(t, fail.Parameters["text"].(string), commandError(cmd, stderr), nodes).(string)
	telegramHTML(t, fail, text)
	assert.Equal(t, "❌ <b>Summary failed</b> · Wednesday, Dec 02\n"+held, text)

	assert.Equal(t, head, fixtures.Git(t, dir, "rev-parse", "HEAD"), "nothing committed")
	assert.Empty(t, fixtures.Git(t, dir, "status", "--porcelain"), "nothing written")
	assert.Equal(t, owner, lockFile(t, dir, "owner"), "the lock stays with its holder")
}

func TestAnAddThatCannotGetTheLockSaysWhoHoldsIt(t *testing.T) {
	dir, held := heldLock(t)
	tg := load(t, telegramFile)
	nodes := shortWait(withConfig(dir))
	cmd := command(t, tg, "Lock note", "3", addRetro, nodes)
	require.Error(t, cmd.Run())
	assert.Equal(t, []string{"Reply failed"}, tg.next("Lock note", 1))
	reply := tg.node(t, "Reply failed")
	text, _ := evalExpr(t, reply.Parameters["text"].(string), commandError(cmd, output(cmd)[1]), nodes).(string)
	assert.Equal(t, "Failed: "+held, telegramText(t, reply, text))
	assert.NoDirExists(t, filepath.Join(dir, "events"), "the note is not written")
}

// background starts cmd and returns a channel that gets its result.
func background(t *testing.T, cmd *exec.Cmd) <-chan error {
	t.Helper()
	require.NoError(t, cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	return done
}

// waiting fails the test unless done is still empty after a while.
func waiting(t *testing.T, done <-chan error, cmd *exec.Cmd) {
	t.Helper()
	select {
	case err := <-done:
		require.Failf(t, "the run did not wait for the lock", "%v: %v", err, output(cmd))
	case <-time.After(300 * time.Millisecond):
	}
}

// finished fails the test unless done gets a success soon.
func finished(t *testing.T, done <-chan error, cmd *exec.Cmd) {
	t.Helper()
	select {
	case err := <-done:
		require.NoError(t, err, output(cmd))
	case <-time.After(5 * time.Second):
		require.Fail(t, "the run did not take the free lock")
	}
}

// firstToFinish returns which of the runs started together finishes first,
// as either can take the lock first; it fails the test unless one does soon.
func firstToFinish(t *testing.T, done [2]<-chan error, cmds [2]*exec.Cmd) int {
	t.Helper()
	select {
	case err := <-done[0]:
		require.NoError(t, err, output(cmds[0]))
		return 0
	case err := <-done[1]:
		require.NoError(t, err, output(cmds[1]))
		return 1
	case <-time.After(5 * time.Second):
		require.Fail(t, "neither run took the free lock")
		return -1
	}
}

// dailyRun runs the daily workflow's nodes from the pull to the push for day
// in the log repo clone at dir, in execution id, after Take lock.
func dailyRun(t *testing.T, w workflow, dir, day, id string) {
	t.Helper()
	nodes := dailyNodes(dir, day)
	_, stderr, err := runCommand(t, w, "Pull log repo", id, nil, nodes)
	require.NoError(t, err, stderr)
	load := runCode(t, w, "Load day", loadDay(dir, day))
	require.Len(t, load.Out, 1)
	require.True(t, ifTrue(t, w, "Has events?", load.Out[0], nil), day)
	nodes["Load day"] = load.Out
	prompt, _ := load.Out[0]["user"].(string)
	answer, _ := dataOnly(prompt)
	checked := runCode(t, w, "Check answer", codeRun{Items: []map[string]any{llmReply(answer, nil)}, Nodes: nodes})
	require.Len(t, checked.Out, 1)
	_, stderr, err = runCommand(t, w, "Commit report", id, checked.Out[0], nodes)
	require.NoError(t, err, stderr)
}

// twoDays returns a log repo clone with events on 2026-12-01 and 2026-12-02,
// and its remote.
func twoDays(t *testing.T) (string, string) {
	t.Helper()
	dir := logRepo(t, reportCase{day: "2026-12-01", local: []string{"day.input.jsonl"}}, settings(t, "weekly-days"), "")
	_, remote := eventFiles(t, reportCase{day: "2026-12-02", remote: []string{"add.golden.jsonl"}})
	writeFile(t, dir, "events/2026/12/02.remote.jsonl", remote)
	return dir, clone(t, dir)
}

func TestTwoDailyRunsStartedTogetherTakeTurns(t *testing.T) {
	dir, remote := twoDays(t)
	w := load(t, dailyFile)
	days, ids := [2]string{"2026-12-01", "2026-12-02"}, [2]string{"1", "2"}
	var cmds [2]*exec.Cmd
	var done [2]<-chan error
	for i := range cmds {
		cmds[i] = command(t, w, "Take lock", ids[i], nil, dailyNodes(dir, days[i]))
		done[i] = background(t, cmds[i])
	}
	a := firstToFinish(t, done, cmds)
	b := 1 - a

	waiting(t, done[b], cmds[b])
	dailyRun(t, w, dir, days[a], ids[a])
	// The waiting run may take the freed lock at once, so check who holds it.
	finished(t, done[b], cmds[b])
	assert.Empty(t, output(cmds[b])[0], "the push releases the lock, so no takeover")
	assert.Equal(t, ids[b]+"\n", lockFile(t, dir, "execution"))
	dailyRun(t, w, dir, days[b], ids[b])
	assert.NoDirExists(t, lockDir(dir))

	assert.Equal(t, "docs: "+days[b]+"\ndocs: "+days[a]+"\ninit", fixtures.Git(t, remote, "log", "--format=%s", "main"))
	week := fixtures.Git(t, remote, "show", "main:logs/2026/2026_W49_Nov_30-Dec_04.md")
	assert.Regexp(t, `(?s)## Tuesday - Dec_01.*## Wednesday - Dec_02`, week, "both days, in order")
}

// addAfterLock runs /add's nodes after Lock note for m in the log repo clone
// at dir, in execution id, and returns Add note's output.
func addAfterLock(t *testing.T, w workflow, dir, id string, m message) []map[string]any {
	t.Helper()
	res := addNote(t, w, dir, m)
	require.Empty(t, res.Error)
	require.True(t, added(t, w, res.Out[0]))
	nodes := withConfig(dir)
	nodes["Add note"] = res.Out
	_, stderr, err := runCommand(t, w, "Commit note", id, res.Out[0], nodes)
	require.NoError(t, err, stderr)
	return res.Out
}

func TestAddDuringADailyRunWaitsAndKeepsItsNote(t *testing.T) {
	dir, remote := twoDays(t)
	daily, tg := load(t, dailyFile), load(t, telegramFile)
	_, stderr, err := runCommand(t, daily, "Take lock", "1", nil, dailyNodes(dir, "2026-12-01"))
	require.NoError(t, err, stderr)

	m := message{Text: "Retro with QA 16:30-17:00", Date: 1796116542}
	lock := command(t, tg, "Lock note", "2", map[string]any{"command": "add", "arg": m.Text, "date": m.Date}, withConfig(dir))
	done := background(t, lock)
	waiting(t, done, lock)
	dailyRun(t, daily, dir, "2026-12-01", "1")
	finished(t, done, lock)
	addAfterLock(t, tg, dir, "2", m)
	assert.NoDirExists(t, lockDir(dir), "the note's push releases the lock")

	assert.Equal(t, "chore: remote note for 2026-12-01\ndocs: 2026-12-01\ninit", fixtures.Git(t, remote, "log", "--format=%s", "main"))
	notes := fixtures.Git(t, remote, "show", "main:events/2026/12/01.remote.jsonl")
	assert.Contains(t, notes, `"text":"Retro with QA"`)
}

func TestARunThatFailsAfterTakingTheLockReleasesIt(t *testing.T) {
	dir := emptyClone(t)
	w := load(t, dailyFile)
	nodes := dailyNodes(dir, "2026-12-01")
	for _, name := range []string{"Report failure", "No activity"} {
		assert.Equal(t, []string{"Release lock"}, w.next(name, 0), name)
		assert.Equal(t, "continueRegularOutput", w.node(t, name).OnError, "%s: a failed send still releases", name)
	}
	assert.Empty(t, w.next("Release lock", 0))

	_, stderr, err := runCommand(t, w, "Take lock", "1", nil, nodes)
	require.NoError(t, err, stderr)
	fixtures.Git(t, dir, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	_, _, err = runCommand(t, w, "Pull log repo", "1", nil, nodes)
	require.Error(t, err, "the pull fails and goes on to Report failure")
	_, stderr, err = runCommand(t, w, "Release lock", "1", nil, nodes)
	require.NoError(t, err, stderr)
	assert.NoDirExists(t, lockDir(dir))

	_, stderr, err = runCommand(t, w, "Take lock", "2", nil, nodes)
	require.NoError(t, err, stderr)
	_, _, err = runCommand(t, w, "Commit report", "2",
		map[string]any{"path": "README.md", "generated": "README.md", "day": "2026-12-01"}, nodes)
	require.Error(t, err, "the push fails")
	assert.NoDirExists(t, lockDir(dir), "a failed push releases the lock too")
}

func TestReleaseLeavesAnotherRunsLock(t *testing.T) {
	dir := emptyClone(t)
	w := load(t, dailyFile)
	nodes := dailyNodes(dir, "2026-12-01")
	_, stderr, err := runCommand(t, w, "Take lock", "1", nil, nodes)
	require.NoError(t, err, stderr)
	_, stderr, err = runCommand(t, w, "Release lock", "2", nil, nodes)
	require.NoError(t, err, stderr)
	assert.DirExists(t, lockDir(dir), "run 2 does not hold it")
}

func TestARefusedNoteReleasesTheLock(t *testing.T) {
	dir := emptyClone(t)
	w := load(t, telegramFile)
	assert.ElementsMatch(t, []string{"Reply", "Unlock note"}, w.next("Added?", 1))
	assert.Empty(t, w.next("Unlock note", 0))
	m := map[string]any{"command": "add", "arg": "", "date": 1796116542}
	_, stderr, err := runCommand(t, w, "Lock note", "1", m, withConfig(dir))
	require.NoError(t, err, stderr)
	_, stderr, err = runCommand(t, w, "Unlock note", "1", nil, withConfig(dir))
	require.NoError(t, err, stderr)
	assert.NoDirExists(t, lockDir(dir))

	_, stderr, err = runCommand(t, w, "Lock note", "2", m, withConfig(dir))
	require.NoError(t, err, stderr)
	fixtures.Git(t, dir, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	writeFile(t, dir, "events/2026/12/01.remote.jsonl", []byte("{}\n"))
	_, _, err = runCommand(t, w, "Commit note", "2", map[string]any{"day": "2026-12-01"}, withConfig(dir))
	require.Error(t, err, "the push fails")
	assert.NoDirExists(t, lockDir(dir), "a failed push releases the lock")
}

// thrown returns the message of the error a Code node run threw.
func thrown(t *testing.T, res codeResult) string {
	t.Helper()
	require.NotEmpty(t, res.Error, "the node throws")
	first, _, _ := strings.Cut(res.Error, "\n")
	return strings.TrimPrefix(first, "Error: ")
}

func TestANoteThatCannotBeWrittenReleasesTheLock(t *testing.T) {
	dir := emptyClone(t)
	w := load(t, telegramFile)
	assert.Equal(t, "continueErrorOutput", w.node(t, "Add note").OnError)
	assert.ElementsMatch(t, []string{"Reply failed", "Unlock note"}, w.next("Add note", 1))
	assert.Equal(t, "continueRegularOutput", w.node(t, "Reply failed").OnError, "a failed send still releases")

	_, stderr, err := runCommand(t, w, "Lock note", "1", addRetro, withConfig(dir))
	require.NoError(t, err, stderr)
	writeFile(t, dir, "events/2026", []byte("not a folder\n"))
	msg := thrown(t, addNote(t, w, dir, message{Text: "Retro 16:30-17:00", Date: 1796116542}))
	assert.Contains(t, msg, "ENOTDIR")

	_, stderr, err = runCommand(t, w, "Unlock note", "1", nil, withConfig(dir))
	require.NoError(t, err, stderr)
	assert.NoDirExists(t, lockDir(dir))
	nodes := withConfig(dir)
	nodes["Lock note"] = []map[string]any{{"exitCode": 0, "stdout": "", "stderr": ""}}
	reply := w.node(t, "Reply failed")
	text, _ := evalExpr(t, reply.Parameters["text"].(string), map[string]any{"error": msg}, nodes).(string)
	assert.Equal(t, "Failed: "+msg, telegramText(t, reply, text))
}

// staleOwner holds the stale lock in the tests.
const staleOwner = "DevTrack Telegram, execution 7, day 2026-11-30, since 2026-11-30T01:00:00Z"

// staleLock leaves a lock in the clone at dir taken age ago by staleOwner.
func staleLock(t *testing.T, dir string, age time.Duration) {
	t.Helper()
	l := lockDir(dir)
	require.NoError(t, os.Mkdir(l, 0o755))
	writeFile(t, l, "owner", []byte(staleOwner+"\n"))
	writeFile(t, l, "execution", []byte("7\n"))
	writeFile(t, l, "since", []byte(strconv.FormatInt(time.Now().Add(-age).Unix(), 10)+"\n"))
}

func TestALockIsStaleAfterTwentyMinutes(t *testing.T) {
	t.Parallel()
	for _, file := range []string{dailyFile, telegramFile} {
		assert.Equal(t, float64(20*60), configValue(t, load(t, file), "config.lockStale"), file)
	}
}

func TestAStaleLockIsTakenOverAndReported(t *testing.T) {
	dir := emptyClone(t)
	staleLock(t, dir, 1201*time.Second)
	w := load(t, dailyFile)
	stdout, stderr, err := runCommand(t, w, "Take lock", "1", nil, dailyNodes(dir, "2026-12-07"))
	require.NoError(t, err, stderr)
	took := "Took over a stale lock of " + staleOwner + "."
	assert.Equal(t, took, stdout)
	assert.Equal(t, "1\n", lockFile(t, dir, "execution"))
	lock := []map[string]any{{"exitCode": 0, "stdout": stdout, "stderr": ""}}

	texts := reportCardAfter(t, lock, map[string]any{"section": standupSection, "fallback": false}, map[string]any{"id": "f1"})
	require.NotEmpty(t, texts)
	assert.Contains(t, texts[0], "\n⚠️ "+took+"\n")

	nodes := dailyNodes(dir, "2026-12-07")
	nodes["Take lock"] = lock
	idle := w.node(t, "No activity")
	text, _ := evalExpr(t, idle.Parameters["text"].(string), map[string]any{"empty": true}, nodes).(string)
	telegramHTML(t, idle, text)
	assert.Equal(t, "\U0001F4ED <b>No activity</b> · Monday, Dec 07\nNo Git activity today.\n⚠️ "+took, text)

	tg := load(t, telegramFile)
	nodes = withConfig(dir)
	nodes["Lock note"] = lock
	nodes["Add note"] = []map[string]any{{"reply": "Added 1a2b  2026-12-07  work  Retro", "day": "2026-12-07"}}
	added := tg.node(t, "Reply added")
	text, _ = evalExpr(t, added.Parameters["text"].(string), map[string]any{}, nodes).(string)
	assert.Equal(t, "Added 1a2b  2026-12-07  work  Retro\n⚠️ "+took, telegramText(t, added, text))
}

func TestAFreshLockIsNotTakenOver(t *testing.T) {
	dir := emptyClone(t)
	staleLock(t, dir, 1190*time.Second)
	_, stderr, err := runCommand(t, load(t, dailyFile), "Take lock", "1", nil, shortWait(dailyNodes(dir, "2026-12-07")))
	require.Error(t, err)
	assert.Equal(t, "The log repo is locked by "+staleOwner+".", stderr)
}

// ownerDay matches the expression for the day in a lock's owner.
var ownerDay = regexp.MustCompile(`, day \{\{ .*? \}\}"; `)

func TestLockCommandsStayTheSame(t *testing.T) {
	t.Parallel()
	// The workflows take and release the same lock, so the copies of its
	// commands must not drift apart.
	daily, tg := load(t, dailyFile), load(t, telegramFile)
	take := func(w workflow, name string) string {
		return ownerDay.ReplaceAllString(w.node(t, name).Parameters["command"].(string), ", day DAY\"; ")
	}
	assert.Contains(t, take(daily, "Take lock"), `, day DAY"; `)
	assert.Equal(t, take(daily, "Take lock"), take(tg, "Lock note"))

	release := daily.node(t, "Release lock").Parameters["command"].(string)
	assert.Equal(t, release, tg.node(t, "Unlock note").Parameters["command"])
	for _, c := range []struct {
		w    workflow
		name string
	}{{daily, "Commit report"}, {tg, "Commit note"}} {
		cmd := c.w.node(t, c.name).Parameters["command"].(string)
		assert.True(t, strings.HasSuffix(cmd, "; s=$?; "+strings.TrimPrefix(release, "=")+"; exit $s"), c.name)
	}
}

func TestOnlyOneRunTakesOverAStaleLock(t *testing.T) {
	dir := emptyClone(t)
	staleLock(t, dir, 1201*time.Second)
	w := load(t, dailyFile)
	// Two runs read the stale lock's since, then stall while a third takes it over.
	ids, gate := []string{"2", "3"}, t.TempDir()
	var slow []*exec.Cmd
	var done []<-chan error
	for _, id := range ids {
		cmd := command(t, w, "Take lock", id, nil, waitFor(dailyNodes(dir, "2026-12-0"+id), 3))
		slowCat(t, cmd, gate)
		slow, done = append(slow, cmd), append(done, background(t, cmd))
	}
	require.Eventually(t, func() bool { return sinceReads(gate) == len(ids) },
		10*time.Second, 10*time.Millisecond, "both runs read the stale since")
	_, stderr, err := runCommand(t, w, "Take lock", "1", nil, dailyNodes(dir, "2026-12-01"))
	require.NoError(t, err, stderr)
	openGate(t, gate)

	holders := []string{"1"}
	for i, d := range done {
		if err := <-d; err == nil {
			holders = append(holders, ids[i])
		} else {
			assert.Contains(t, output(slow[i])[1], "The log repo is locked by DevTrack daily summary, execution 1,", ids[i])
		}
	}
	assert.Equal(t, []string{"1"}, holders, "exactly one run holds the lock")
	assert.Equal(t, "1\n", lockFile(t, dir, "execution"))
	assert.NoDirExists(t, guardDir(dir), "the takeover guard is removed")
}

func TestAGuardLeftByACrashGoesStaleToo(t *testing.T) {
	dir := emptyClone(t)
	staleLock(t, dir, 1201*time.Second)
	require.NoError(t, os.Mkdir(guardDir(dir), 0o755))
	old := time.Now().Add(-61 * time.Second)
	require.NoError(t, os.Chtimes(guardDir(dir), old, old))
	stdout, stderr, err := runCommand(t, load(t, dailyFile), "Take lock", "1", nil, waitFor(dailyNodes(dir, "2026-12-07"), 2))
	require.NoError(t, err, stderr)
	assert.Equal(t, "Took over a stale lock of "+staleOwner+".", stdout)
	assert.Equal(t, "1\n", lockFile(t, dir, "execution"))
	assert.NoDirExists(t, guardDir(dir))
}

func TestAFreshGuardIsWaitedFor(t *testing.T) {
	dir := emptyClone(t)
	staleLock(t, dir, 1201*time.Second)
	require.NoError(t, os.Mkdir(guardDir(dir), 0o755))
	_, stderr, err := runCommand(t, load(t, dailyFile), "Take lock", "1", nil, waitFor(dailyNodes(dir, "2026-12-07"), 1))
	require.Error(t, err, "another run is taking the lock over")
	assert.Equal(t, "The log repo is locked by "+staleOwner+".", stderr)
	assert.Equal(t, "7\n", lockFile(t, dir, "execution"))
	assert.DirExists(t, guardDir(dir), "the other run's guard stays")
}

func TestAStoppedTakeoverRemovesItsGuard(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows can't send SIGTERM; the lock runs only under Linux sh")
	}
	dir := emptyClone(t)
	staleLock(t, dir, 1201*time.Second)
	cmd := command(t, load(t, dailyFile), "Take lock", "1", nil, dailyNodes(dir, "2026-12-07"))
	stopAtGuard(t, cmd, "mkdir", func() {})
	assert.NoDirExists(t, guardDir(dir), "the guard goes with the run")
}

func TestAStoppedRunLeavesAGuardTakenAfterItsOwn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows can't send SIGTERM; the lock runs only under Linux sh")
	}
	dir := emptyClone(t)
	staleLock(t, dir, 1201*time.Second)
	cmd := command(t, load(t, dailyFile), "Take lock", "1", nil, dailyNodes(dir, "2026-12-07"))
	// Another run takes the guard once this one has removed its own.
	stopAtGuard(t, cmd, "rmdir", func() { require.NoError(t, os.Mkdir(guardDir(dir), 0o755)) })
	assert.DirExists(t, guardDir(dir), "the other run's guard stays")
}

// stopAtGuard runs cmd until its step ("mkdir" or "rmdir") on the takeover
// guard, holds it there, calls before, then stops the run with SIGTERM.
func stopAtGuard(t *testing.T, cmd *exec.Cmd, step string, before func()) {
	t.Helper()
	gate := t.TempDir()
	cmd.Args[2] = string(fixtures.N8nFile(t, "slowguard.sh")) + cmd.Args[2]
	cmd.Env = append(os.Environ(), "GUARD_GATE="+filepath.ToSlash(gate), "GUARD_STEP="+step)
	done := background(t, cmd)
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(gate, step)); return err == nil },
		10*time.Second, 10*time.Millisecond, "the run does %s at the guard", step)
	before()
	require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))
	openGate(t, gate)
	require.Error(t, <-done, "the run stops")
}

// brokenLock leaves a lock in the clone at dir as staleLock does, whose
// since file holds since, or is missing when since is nil, last changed age ago.
func brokenLock(t *testing.T, dir string, since []byte, age time.Duration) {
	t.Helper()
	staleLock(t, dir, age)
	l := lockDir(dir)
	require.NoError(t, os.Remove(filepath.Join(l, "since")))
	if since != nil {
		writeFile(t, l, "since", since)
	}
	at := time.Now().Add(-age)
	require.NoError(t, os.Chtimes(l, at, at))
}

func TestALockWithoutAUsableSinceGoesStaleByItsAge(t *testing.T) {
	for name, since := range map[string][]byte{"missing": nil, "not a number": []byte("soon\n"), "empty": {}} {
		t.Run(name, func(t *testing.T) {
			dir := emptyClone(t)
			brokenLock(t, dir, since, 1201*time.Second)
			stdout, stderr, err := runCommand(t, load(t, dailyFile), "Take lock", "1", nil, shortWait(dailyNodes(dir, "2026-12-07")))
			require.NoError(t, err, stderr)
			assert.NotContains(t, stderr, "Illegal number")
			assert.Equal(t, "Took over a stale lock of "+staleOwner+".", stdout)
			assert.Equal(t, "1\n", lockFile(t, dir, "execution"))
		})
	}
}

func TestALockWithoutAUsableSinceIsKeptWhileItIsNew(t *testing.T) {
	for name, since := range map[string][]byte{"missing": nil, "not a number": []byte("soon\n")} {
		t.Run(name, func(t *testing.T) {
			dir := emptyClone(t)
			brokenLock(t, dir, since, 0)
			_, stderr, err := runCommand(t, load(t, dailyFile), "Take lock", "1", nil, shortWait(dailyNodes(dir, "2026-12-07")))
			require.Error(t, err)
			assert.Equal(t, "The log repo is locked by "+staleOwner+".", stderr, "a run may still be writing it")
			assert.Equal(t, "7\n", lockFile(t, dir, "execution"))
		})
	}
}

func TestAStaleTakeoverIsReportedWhenTheRunFails(t *testing.T) {
	dir := emptyClone(t)
	took := "Took over a stale lock of " + staleOwner + "."
	lock := []map[string]any{{"exitCode": 0, "stdout": took, "stderr": ""}}

	daily := load(t, dailyFile)
	nodes := dailyNodes(dir, "2026-12-07")
	nodes["Take lock"] = lock
	fail := daily.node(t, "Report failure")
	text, _ := evalExpr(t, fail.Parameters["text"].(string), map[string]any{"error": "Command failed: git pull\nfatal: no remote"}, nodes).(string)
	telegramHTML(t, fail, text)
	assert.Equal(t, "❌ <b>Summary failed</b> · Monday, Dec 07\nfatal: no remote\n⚠️ "+took, text)

	tg := load(t, telegramFile)
	in := addRun(dir, []map[string]any{{"command": "add", "arg": "", "date": 1796116542}})
	in.Items = lock
	res := tryCode(t, tg, "Add note", in)
	require.Empty(t, res.Error)
	assert.Equal(t, "Failed: entry has no text\n⚠️ "+took, res.Out[0]["reply"], "a refused note")

	nodes = withConfig(dir)
	nodes["Lock note"] = lock
	reply := tg.node(t, "Reply failed")
	text, _ = evalExpr(t, reply.Parameters["text"].(string), map[string]any{"error": "ENOTDIR: not a directory"}, nodes).(string)
	assert.Equal(t, "Failed: ENOTDIR: not a directory\n⚠️ "+took, telegramText(t, reply, text), "a note that can't be written")
}

func TestAFailureWithoutATakeoverSaysNothingOfIt(t *testing.T) {
	// From the lock's own error output, the lock node has no result to read.
	daily := load(t, dailyFile)
	fail := daily.node(t, "Report failure")
	text, _ := evalExpr(t, fail.Parameters["text"].(string), map[string]any{"error": "locked"}, dailyNodes(t.TempDir(), "2026-12-07")).(string)
	assert.Equal(t, "❌ <b>Summary failed</b> · Monday, Dec 07\nlocked", text)

	tg := load(t, telegramFile)
	reply := tg.node(t, "Reply failed")
	text, _ = evalExpr(t, reply.Parameters["text"].(string), map[string]any{"error": "locked"}, withConfig(t.TempDir())).(string)
	assert.Equal(t, "Failed: locked", text)
}
