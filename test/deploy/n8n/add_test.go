package n8n_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/test/fixtures"
)

// message is a Telegram /add, its text after the command and its Unix time.
type message struct {
	Text string `json:"text"`
	Date int64  `json:"date"`
}

// addNote runs the Add note node for m against the log repo in dir.
func addNote(t *testing.T, w workflow, dir string, m message) codeResult {
	t.Helper()
	return tryCode(t, w, "Add note", addRun(dir, []map[string]any{{"command": "add", "arg": m.Text, "date": m.Date}}))
}

// addRun is Add note's run for Route's output route in the log repo at dir,
// as the workflow hands it on: Lock note's result as its input.
func addRun(dir string, route []map[string]any) codeRun {
	nodes := withConfig(dir)
	nodes["Route"] = route
	return codeRun{Items: []map[string]any{{"exitCode": 0, "stdout": "", "stderr": ""}}, Nodes: nodes, Strict: true}
}

func TestAddWritesRemoteEvents(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	var msgs []message
	require.NoError(t, json.Unmarshal(fixtures.N8nFile(t, "add.input.json"), &msgs))

	dir := t.TempDir()
	var want []string
	for _, m := range msgs {
		res := addNote(t, w, dir, m)
		require.Empty(t, res.Error, m.Text)
		require.Len(t, res.Out, 1)
		entry, err := collector.ParseEntry(m.Text)
		require.NoError(t, err)
		b, err := json.Marshal(entry.Note(time.Unix(m.Date, 0).In(jakarta)))
		require.NoError(t, err)
		want = append(want, string(b))
		assert.Contains(t, res.Out[0]["reply"], "Added", m.Text)
	}

	day1 := readLines(t, filepath.Join(dir, "events", "2026", "12", "01.remote.jsonl"))
	day2 := readLines(t, filepath.Join(dir, "events", "2026", "12", "02.remote.jsonl"))
	day4 := readLines(t, filepath.Join(dir, "events", "2026", "12", "04.remote.jsonl"))
	got := slices.Concat(day1, day2, day4)
	assert.Equal(t, want, got, "the same lines devtrack add writes")
	assert.Len(t, day2, 1, "a note after midnight in the user's zone goes to the next day")
	for _, line := range got {
		var e event.Event
		require.NoError(t, json.Unmarshal([]byte(line), &e), line)
		require.NoError(t, e.Validate(), line)
		assert.Equal(t, event.Version, e.V)
		assert.Equal(t, e.ComputeID(), e.ID, line)
	}
	fixtures.AssertN8nFile(t, "add.golden.jsonl", []byte(strings.Join(got, "\n")+"\n"))
}

func TestAddSkipsARepeatedNote(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	dir := t.TempDir()
	m := message{Text: "Retro with QA 16:30-17:00", Date: 1796116542}
	addNote(t, w, dir, m)
	addNote(t, w, dir, m)
	assert.Len(t, readLines(t, filepath.Join(dir, "events", "2026", "12", "01.remote.jsonl")), 1)
}

func TestAddRejectsBadEntries(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	for _, text := range []string{"", "  #app 09:00-10:00", "Standup 10:00-09:00", "Standup 25:00-26:00"} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			res := addNote(t, w, dir, message{Text: text, Date: 1796116542})
			require.Empty(t, res.Error)
			require.Len(t, res.Out, 1)
			_, want := collector.ParseEntry(text)
			require.Error(t, want)
			assert.Equal(t, "Failed: "+want.Error(), res.Out[0]["reply"])
			assert.NoDirExists(t, filepath.Join(dir, "events"))
		})
	}
}

// readLines returns the lines of the file at path.
func readLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

// added reports whether the Added? node sends item from Add note on to Commit note.
func added(t *testing.T, w workflow, item map[string]any) bool {
	t.Helper()
	return ifTrue(t, w, "Added?", item, nil)
}

func TestAddRefusalRepliesWithoutGit(t *testing.T) {
	t.Parallel()
	w := load(t, telegramFile)
	assert.Equal(t, []string{"Added?"}, w.next("Add note", 0))
	assert.Equal(t, []string{"Commit note"}, w.next("Added?", 0))
	assert.ElementsMatch(t, []string{"Reply", "Unlock note"}, w.next("Added?", 1))
	assert.NotContains(t, w.node(t, "Unlock note").Parameters["command"], "git ", "it only frees the lock")
	assert.Empty(t, w.Connections["Reply"], "nothing runs after the reply")
	for _, text := range []string{"", "Standup 10:00-09:00"} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			res := addNote(t, w, t.TempDir(), message{Text: text, Date: 1796116542})
			require.Len(t, res.Out, 1)
			assert.False(t, added(t, w, res.Out[0]), "a refusal takes the reply branch")
			reply := w.node(t, "Reply").Parameters["text"].(string)
			assert.Equal(t, res.Out[0]["reply"], evalExpr(t, reply, res.Out[0], nil))
		})
	}
}

func TestAddCommitsAndPushesTheFirstNote(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh to run Execute Command with")
	}
	fixtures.IsolateGit(t)
	remote := t.TempDir()
	fixtures.Git(t, remote, "init", "-q", "--bare", "-b", "main")
	dir := t.TempDir()
	fixtures.Git(t, dir, "init", "-q", "-b", "main")
	writeFile(t, dir, "README.md", []byte("# Work log\n"))
	fixtures.Git(t, dir, "add", "README.md")
	fixtures.Git(t, dir, "commit", "-q", "-m", "init")
	fixtures.Git(t, dir, "remote", "add", "origin", remote)
	fixtures.Git(t, dir, "push", "-q", "-u", "origin", "main")
	require.NoDirExists(t, filepath.Join(dir, "events"))

	w := load(t, telegramFile)
	res := addNote(t, w, dir, message{Text: "Retro with QA 16:30-17:00", Date: 1796116542})
	require.Empty(t, res.Error)
	require.Len(t, res.Out, 1)
	nodes := withConfig(dir)
	nodes["Add note"] = res.Out
	nodes["Lock note"] = []map[string]any{{"exitCode": 0, "stdout": "", "stderr": ""}}
	require.True(t, added(t, w, res.Out[0]), "a note goes on to Commit note")

	cmd := exec.Command(sh, "-c", evalExpr(t, w.node(t, "Commit note").Parameters["command"].(string), res.Out[0], nodes).(string))
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Equal(t, "chore: remote note for 2026-12-01", fixtures.Git(t, remote, "log", "-1", "--format=%s", "main"))
	note := readLines(t, filepath.Join(dir, "events", "2026", "12", "01.remote.jsonl"))
	assert.Equal(t, strings.Join(note, "\n"), fixtures.Git(t, remote, "show", "main:events/2026/12/01.remote.jsonl"))

	assert.Equal(t, []string{"Reply added"}, w.next("Commit note", 0))
	text := w.node(t, "Reply added").Parameters["text"].(string)
	assert.Equal(t, res.Out[0]["reply"], evalExpr(t, text, map[string]any{}, nodes))
}
