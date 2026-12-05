package platform

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	helperEnv     = "DEVTRACK_LOCK_HELPER"
	linesPerAgent = 50
	linePayload   = 64
)

var lineRE = regexp.MustCompile(`^w\d+-\d+:x{64}$`)

// appendLines appends n lines to data while holding the lock on lockPath.
// Each line is written in three separate writes, so without the lock lines
// from different writers would interleave.
func appendLines(ctx context.Context, lockPath, data string, id int) error {
	for i := range linesPerAgent {
		if err := appendLine(ctx, lockPath, data, fmt.Sprintf("w%d-%d:", id, i)); err != nil {
			return err
		}
	}
	return nil
}

func appendLine(ctx context.Context, lockPath, data, prefix string) error {
	l, err := Lock(ctx, lockPath)
	if err != nil {
		return err
	}
	defer func() { _ = l.Close() }()
	f, err := os.OpenFile(data, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for _, part := range []string{prefix, strings.Repeat("x", linePayload), "\n"} {
		if _, err := f.WriteString(part); err != nil {
			return err
		}
		time.Sleep(50 * time.Microsecond)
	}
	return nil
}

func assertWholeLines(t *testing.T, data string, want int) {
	t.Helper()
	f, err := os.Open(data)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	got := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		assert.Regexp(t, lineRE, sc.Text())
		got++
	}
	require.NoError(t, sc.Err())
	assert.Equal(t, want, got)
}

func TestLockGoroutinesNeverInterleave(t *testing.T) {
	dir := t.TempDir()
	lockPath, data := filepath.Join(dir, "events.lock"), filepath.Join(dir, "events.jsonl")
	const writers = 8
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for id := range writers {
		wg.Go(func() { errs <- appendLines(t.Context(), lockPath, data, id) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	assertWholeLines(t, data, writers*linesPerAgent)
}

func TestLockProcessesNeverInterleave(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	dir := t.TempDir()
	lockPath, data := filepath.Join(dir, "events.lock"), filepath.Join(dir, "events.jsonl")
	const procs = 4
	cmds := make([]*exec.Cmd, procs)
	outs := make([]*bytes.Buffer, procs)
	for id := range procs {
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestLockHelperProcess$")
		cmd.Env = append(os.Environ(), helperEnv+"="+strings.Join([]string{lockPath, data, strconv.Itoa(id)}, "|"))
		out := new(bytes.Buffer)
		cmd.Stdout, cmd.Stderr = out, out
		require.NoError(t, cmd.Start())
		cmds[id], outs[id] = cmd, out
	}
	for id, cmd := range cmds {
		require.NoError(t, cmd.Wait(), outs[id].String())
	}
	assertWholeLines(t, data, procs*linesPerAgent)
}

// TestLockHelperProcess is the child of TestLockProcessesNeverInterleave.
func TestLockHelperProcess(t *testing.T) {
	spec := os.Getenv(helperEnv)
	if spec == "" {
		t.Skip("helper process only")
	}
	parts := strings.Split(spec, "|")
	require.Len(t, parts, 3)
	id, err := strconv.Atoi(parts[2])
	require.NoError(t, err)
	require.NoError(t, appendLines(context.Background(), parts[0], parts[1], id))
}

func TestLockIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	var inside, overlaps atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				l, err := Lock(t.Context(), path)
				if !assert.NoError(t, err) {
					return
				}
				if inside.Add(1) > 1 {
					overlaps.Add(1)
				}
				time.Sleep(100 * time.Microsecond)
				inside.Add(-1)
				assert.NoError(t, l.Close())
			}
		})
	}
	wg.Wait()
	assert.Zero(t, overlaps.Load())
}

func TestLockTimesOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	held, err := Lock(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = Lock(ctx, path)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), path)
	// Windows timers can fire slightly early, so allow some slack.
	assert.GreaterOrEqual(t, time.Since(start), 40*time.Millisecond)

	require.NoError(t, held.Close())
	again, err := Lock(t.Context(), path)
	require.NoError(t, err)
	require.NoError(t, again.Close())
}

func TestLockWaitsForRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	held, err := Lock(t.Context(), path)
	require.NoError(t, err)
	time.AfterFunc(30*time.Millisecond, func() { _ = held.Close() })

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	l, err := Lock(ctx, path)
	require.NoError(t, err)
	require.NoError(t, l.Close())
}

func TestLockCloseIsIdempotent(t *testing.T) {
	l, err := Lock(t.Context(), filepath.Join(t.TempDir(), "x.lock"))
	require.NoError(t, err)
	require.NoError(t, l.Close())
	require.NoError(t, l.Close())
	var nilLock *FileLock
	require.NoError(t, nilLock.Close())
}

func TestLockOpenError(t *testing.T) {
	_, err := Lock(t.Context(), filepath.Join(t.TempDir(), "missing", "x.lock"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open lock file")
}

func TestTryLockFailsAtOnceWhileHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	held, err := Lock(t.Context(), path)
	require.NoError(t, err)

	_, err = TryLock(path)
	require.ErrorIs(t, err, ErrLocked)

	require.NoError(t, held.Close())
	l, err := TryLock(path)
	require.NoError(t, err)
	require.NoError(t, l.Close())
}

func TestTryLockSharedLetsOtherSharedHoldersIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	first, err := TryLockShared(path)
	require.NoError(t, err)
	second, err := TryLockShared(path)
	require.NoError(t, err)

	_, err = TryLock(path)
	require.ErrorIs(t, err, ErrLocked)

	require.NoError(t, first.Close())
	require.NoError(t, second.Close())
	held, err := TryLock(path)
	require.NoError(t, err)
	_, err = TryLockShared(path)
	require.ErrorIs(t, err, ErrLocked)
	require.NoError(t, held.Close())
}
