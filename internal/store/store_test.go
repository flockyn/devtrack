package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/platform"
)

const helperEnv = "DEVTRACK_STORE_HELPER"

var jakarta = time.FixedZone("WIB", 7*60*60)

func testPaths(t *testing.T) platform.Paths {
	t.Helper()
	dir := t.TempDir()
	return platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}
}

func at(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, jakarta)
}

func newNote(text string, t time.Time) event.Event {
	return event.Event{Type: event.Note, Time: t, Kind: "work", Text: text}
}

func newCommit(sha string, t time.Time) event.Event {
	return event.Event{Type: event.Commit, Time: t, Repo: "app", SHA: sha, Subject: "Change " + sha}
}

// fileLines returns the lines of path, failing unless each ends with "\n".
func fileLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	require.True(t, len(b) == 0 || b[len(b)-1] == '\n', "file must end with a newline")
	assert.NotContains(t, string(b), "\r", "lines must end with LF only")
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// assertWholeEvents fails unless every line of path is a valid event, and
// returns their count.
func assertWholeEvents(t *testing.T, path string) int {
	t.Helper()
	lines := fileLines(t, path)
	for _, line := range lines {
		var e event.Event
		if assert.NoError(t, json.Unmarshal([]byte(line), &e), line) {
			assert.NoError(t, e.Validate(), line)
		}
	}
	return len(lines)
}

func ids(evs []event.Event) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = e.ID
	}
	return out
}

func TestNewDefaultsToLocal(t *testing.T) {
	s := New(testPaths(t), nil)
	assert.Equal(t, time.Local, s.loc)
}

func TestPathUsesStoreZone(t *testing.T) {
	p := testPaths(t)
	late := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	assert.Equal(t,
		filepath.Join(p.Data, "events", "2027", "01", "01.jsonl"),
		New(p, jakarta).Path(late))
	assert.Equal(t,
		filepath.Join(p.Data, "events", "2026", "12", "31.jsonl"),
		New(p, time.UTC).Path(late))
}

func TestCheckWritable(t *testing.T) {
	paths := testPaths(t)
	s := New(paths, jakarta)
	require.NoError(t, s.CheckWritable(context.Background()))
	entries, err := os.ReadDir(filepath.Join(paths.Data, EventsDir))
	require.NoError(t, err)
	assert.Empty(t, entries, "the probe file is removed")

	require.NoError(t, os.RemoveAll(paths.Data))
	require.NoError(t, os.WriteFile(paths.Data, nil, 0o600))
	err = s.CheckWritable(context.Background())
	assert.ErrorContains(t, err, paths.Data)
}

func TestAppendWritesSealedLines(t *testing.T) {
	s := New(testPaths(t), jakarta)
	e := newCommit("abc", at(1, 9, 0))
	require.NoError(t, s.Append(t.Context(), e))
	lines := fileLines(t, s.Path(e.Time))
	require.Len(t, lines, 1)
	var got event.Event
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &got))
	assert.Equal(t, event.Version, got.V)
	assert.Equal(t, e.ComputeID(), got.ID)
	assert.Contains(t, lines[0], `"time":"2026-12-01T09:00:00+07:00"`)
}

func TestAppendSetsPrivateModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits")
	}
	s := New(testPaths(t), jakarta)
	e := newNote("x", at(1, 9, 0))
	require.NoError(t, s.Append(t.Context(), e))
	info, err := os.Stat(s.Path(e.Time))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	info, err = os.Stat(filepath.Dir(s.Path(e.Time)))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}

func TestAppendSplitsByDayKeepingOrder(t *testing.T) {
	s := New(testPaths(t), jakarta)
	a, b, c := newNote("a", at(1, 23, 0)), newNote("b", at(2, 1, 0)), newNote("c", at(1, 8, 0))
	require.NoError(t, s.Append(t.Context(), a, b, c))
	assert.Len(t, fileLines(t, s.Path(at(1, 0, 0))), 2)
	assert.Len(t, fileLines(t, s.Path(at(2, 0, 0))), 1)
	day1 := fileLines(t, s.Path(at(1, 0, 0)))
	assert.Contains(t, day1[0], `"text":"a"`)
	assert.Contains(t, day1[1], `"text":"c"`)
}

func TestAppendFilesCorrectionOnTargetDay(t *testing.T) {
	s := New(testPaths(t), jakarta)
	n := newNote("a", at(1, 9, 0)).Sealed()
	require.NoError(t, s.Append(t.Context(), n))
	require.NoError(t, s.Append(t.Context(), event.Remove(n, at(3, 9, 0))))
	assert.Len(t, fileLines(t, s.Path(n.Time)), 2)
	assert.NoFileExists(t, s.Path(at(3, 9, 0)))
	got, err := s.Day(t.Context(), n.Time)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestAppendRejectsInvalidWithoutWriting(t *testing.T) {
	s := New(testPaths(t), jakarta)
	good := newNote("a", at(1, 9, 0))
	bad := newNote("", at(1, 10, 0))
	err := s.Append(t.Context(), good, bad)
	require.ErrorIs(t, err, event.ErrNoText)
	assert.NoFileExists(t, s.Path(good.Time))
}

func TestAppendNothing(t *testing.T) {
	p := testPaths(t)
	require.NoError(t, New(p, jakarta).Append(t.Context()))
	assert.NoDirExists(t, p.State)
}

func TestAppendRepairsTornLine(t *testing.T) {
	s := New(testPaths(t), jakarta)
	e := newNote("a", at(1, 9, 0))
	path := s.Path(e.Time)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(`{"v":1,"id":"to`), 0o600))
	require.NoError(t, s.Append(t.Context(), e))
	lines := fileLines(t, path)
	require.Len(t, lines, 2)
	assert.Equal(t, `{"v":1,"id":"to`, lines[0])
	got, err := s.Day(t.Context(), e.Time)
	require.NoError(t, err)
	assert.Equal(t, []string{e.ComputeID()}, ids(got))
}

func TestAppendWaitsForLock(t *testing.T) {
	p := testPaths(t)
	s := New(p, jakarta)
	require.NoError(t, os.MkdirAll(p.State, 0o700))
	held, err := platform.Lock(t.Context(), filepath.Join(p.State, LockFileName))
	require.NoError(t, err)
	defer func() { _ = held.Close() }()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = s.Append(ctx, newNote("a", at(1, 9, 0)))
	require.ErrorIs(t, err, context.Canceled)
}

func TestAppendStateDirError(t *testing.T) {
	p := testPaths(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(p.State), 0o700))
	require.NoError(t, os.WriteFile(p.State, nil, 0o600))
	err := New(p, jakarta).Append(t.Context(), newNote("a", at(1, 9, 0)))
	require.ErrorContains(t, err, "create state dir")
}

func TestAppendDayDirError(t *testing.T) {
	p := testPaths(t)
	require.NoError(t, os.MkdirAll(p.Data, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(p.Data, EventsDir), nil, 0o600))
	err := New(p, jakarta).Append(t.Context(), newNote("a", at(1, 9, 0)))
	require.ErrorContains(t, err, "create day dir")
}

func TestAppendOpenError(t *testing.T) {
	s := New(testPaths(t), jakarta)
	e := newNote("a", at(1, 9, 0))
	require.NoError(t, os.MkdirAll(s.Path(e.Time), 0o700))
	err := s.Append(t.Context(), e)
	require.ErrorContains(t, err, "open day file")
}

// writerPlan returns, per writer, the batches it appends: each batch is one
// Append call. Notes carry fuzz bytes in their text; some batches replay the
// writer's previous note or add a commit.
func writerPlan(seed []byte) [][][]event.Event {
	if len(seed) == 0 {
		return nil
	}
	writers := 2 + int(seed[0]%3)
	data := seed[1:]
	if len(data) > 32 {
		data = data[:32]
	}
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, jakarta)
	plan := make([][][]event.Event, writers)
	prev := make([]event.Event, writers)
	for j, b := range data {
		w := j % writers
		chunk := data[j:min(j+8, len(data))]
		n := newNote(fmt.Sprintf("w%d-%d %s", w, j, chunk), base.Add(time.Duration(b%48)*30*time.Minute))
		batch := []event.Event{n}
		if b%4 == 0 && prev[w].Text != "" {
			batch = append(batch, prev[w])
		}
		if b%7 == 0 {
			batch = append(batch, newCommit(fmt.Sprintf("%02x%04x", w, j), base.Add(36*time.Hour)))
		}
		prev[w] = n
		plan[w] = append(plan[w], batch)
	}
	return plan
}

func FuzzAppendInterleavedWriters(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12})
	f.Add([]byte("\x02\"quoted\"\nnew line\r\n{\"v\":1}\x00\xff\xfe"))
	f.Add(bytes.Repeat([]byte{28, 0, 47, 14}, 8))
	f.Fuzz(func(t *testing.T, seed []byte) {
		s := New(testPaths(t), jakarta)
		plan := writerPlan(seed)
		var wg sync.WaitGroup
		for _, batches := range plan {
			wg.Go(func() {
				for _, batch := range batches {
					assert.NoError(t, s.Append(t.Context(), batch...))
				}
			})
		}
		wg.Wait()

		days := map[string]*fuzzDay{}
		for _, batches := range plan {
			for _, batch := range batches {
				for _, e := range batch {
					path := s.Path(e.Time)
					d, ok := days[path]
					if !ok {
						d = &fuzzDay{at: e.Time, ids: map[string]bool{}}
						days[path] = d
					}
					d.lines++
					d.ids[e.ComputeID()] = true
				}
			}
		}
		for path, d := range days {
			assert.Equal(t, d.lines, assertWholeEvents(t, path), path)
			got, err := s.Day(t.Context(), d.at)
			require.NoError(t, err)
			assert.ElementsMatch(t, slices.Collect(maps.Keys(d.ids)), ids(got))
			assert.True(t, slices.IsSortedFunc(got, func(a, b event.Event) int { return a.Time.Compare(b.Time) }))
		}
	})
}

// fuzzDay is what a fuzz run expects of one day file.
type fuzzDay struct {
	at    time.Time
	lines int
	ids   map[string]bool
}

func TestAppendProcessesNeverCorrupt(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	p := testPaths(t)
	const procs, perProc = 3, 20
	cmds := make([]*exec.Cmd, procs)
	outs := make([]*bytes.Buffer, procs)
	for id := range procs {
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestAppendHelperProcess$")
		cmd.Env = append(os.Environ(), helperEnv+"="+strings.Join([]string{p.Data, p.State, strconv.Itoa(id), strconv.Itoa(perProc)}, "|"))
		out := new(bytes.Buffer)
		cmd.Stdout, cmd.Stderr = out, out
		require.NoError(t, cmd.Start())
		cmds[id], outs[id] = cmd, out
	}
	for id, cmd := range cmds {
		require.NoError(t, cmd.Wait(), outs[id].String())
	}
	s := New(p, jakarta)
	day := at(1, 0, 0)
	assert.Equal(t, procs*perProc*2, assertWholeEvents(t, s.Path(day)))
	got, err := s.Day(t.Context(), day)
	require.NoError(t, err)
	assert.Len(t, got, procs*perProc)
}

// TestAppendHelperProcess is the child of TestAppendProcessesNeverCorrupt. It
// appends each of its notes twice, as a replayed hook would.
func TestAppendHelperProcess(t *testing.T) {
	spec := os.Getenv(helperEnv)
	if spec == "" {
		t.Skip("helper process only")
	}
	parts := strings.Split(spec, "|")
	require.Len(t, parts, 4)
	n, err := strconv.Atoi(parts[3])
	require.NoError(t, err)
	s := New(platform.Paths{Data: parts[0], State: parts[1]}, jakarta)
	for i := range n {
		e := newNote(fmt.Sprintf("p%s-%d", parts[2], i), at(1, 9, i))
		require.NoError(t, s.Append(context.Background(), e, e))
	}
}

func TestUnderKeepsTheZoneForAnotherDataDir(t *testing.T) {
	data := t.TempDir()
	late := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC) // 01:00 on Dec 1 in WIB
	got := New(testPaths(t), jakarta).Under(data).Path(late)
	assert.Equal(t, filepath.Join(data, EventsDir, "2026", "12", "01.jsonl"), got)
}

func TestRemoveDeletesTheDayFile(t *testing.T) {
	s := New(testPaths(t), jakarta)
	require.NoError(t, s.Append(t.Context(), newNote("a", at(1, 9, 0)), newNote("b", at(2, 9, 0))))

	require.NoError(t, s.Remove(t.Context(), at(1, 0, 0)))
	require.NoError(t, s.Remove(t.Context(), at(3, 0, 0)), "a day without a file")

	assert.NoFileExists(t, s.Path(at(1, 0, 0)))
	assert.FileExists(t, s.Path(at(2, 0, 0)))
}
