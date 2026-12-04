package schtasks

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
	mocks "github.com/flockyn/devtrack/test/mocks/scheduler"
)

var (
	query       = schtasks("/Query", "/TN", "devtrack-daily")
	remove      = schtasks("/Delete", "/TN", "devtrack-daily", "/F")
	errNotFound = errors.New("schtasks /Query /TN devtrack-daily: exit status 1: ERROR: The system cannot find the file specified.")
)

func schtasks(args ...string) scheduler.Command {
	return scheduler.Command{Name: "schtasks", Args: args}
}

func newTask(t *testing.T) (Task, *mocks.MockRunner) {
	t.Helper()
	run := mocks.NewMockRunner(t)
	return Task{Dir: filepath.Join(t.TempDir(), "state"), Local: time.UTC, Run: run}, run
}

func create(t Task) scheduler.Command {
	return schtasks("/Create", "/XML", filepath.Join(t.Dir, "devtrack-daily.xml"), "/TN", "devtrack-daily", "/F")
}

// readUTF16 returns the UTF-16LE file at path as a string, checking its BOM.
func readUTF16(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(b), 2)
	require.Equal(t, []byte{0xFF, 0xFE}, b[:2], "byte order mark")
	units := make([]uint16, (len(b)-2)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2+2*i:])
	}
	return string(utf16.Decode(units))
}

func TestInstallCreatesTheTaskFromItsDefinition(t *testing.T) {
	task, run := newTask(t)
	var written string
	run.EXPECT().Run(mock.Anything, create(task)).Run(func(context.Context, scheduler.Command) {
		written = readUTF16(t, filepath.Join(task.Dir, "devtrack-daily.xml"))
	}).Return("SUCCESS: The scheduled task \"devtrack-daily\" has successfully been created.\n", nil).Once()

	require.NoError(t, task.Install(context.Background(), weekdays()))

	assert.Contains(t, written, `<?xml version="1.0" encoding="UTF-16"?>`)
	assert.Contains(t, written, "<StartWhenAvailable>true</StartWhenAvailable>")
	assert.Contains(t, written, `<Arguments>--headless "C:\Users\you\My Apps\devtrack.exe" daily</Arguments>`)
	assert.NoFileExists(t, filepath.Join(task.Dir, "devtrack-daily.xml"))
}

func TestInstallFailsWhenSchtasksFails(t *testing.T) {
	task, run := newTask(t)
	run.EXPECT().Run(mock.Anything, create(task)).Return("", assert.AnError).Once()

	assert.ErrorIs(t, task.Install(context.Background(), weekdays()), assert.AnError)
	assert.NoFileExists(t, filepath.Join(task.Dir, "devtrack-daily.xml"))
}

func TestInstalledQueriesTheTask(t *testing.T) {
	for name, tt := range map[string]struct {
		err  error
		want bool
	}{"found": {nil, true}, "not found": {errNotFound, false}} {
		t.Run(name, func(t *testing.T) {
			task, run := newTask(t)
			run.EXPECT().Run(mock.Anything, query).Return("", tt.err).Once()

			installed, err := task.Installed(context.Background())
			require.NoError(t, err)
			assert.Equal(t, tt.want, installed)
		})
	}
}

func TestInstalledFailsWhenSchtasksFails(t *testing.T) {
	task, run := newTask(t)
	run.EXPECT().Run(mock.Anything, query).Return("", assert.AnError).Once()

	_, err := task.Installed(context.Background())
	assert.ErrorIs(t, err, assert.AnError)
}

func TestRemoveDeletesTheTask(t *testing.T) {
	for name, err := range map[string]error{"found": nil, "not found": errNotFound} {
		t.Run(name, func(t *testing.T) {
			task, run := newTask(t)
			run.EXPECT().Run(mock.Anything, remove).Return("", err).Once()

			assert.NoError(t, task.Remove(context.Background()))
		})
	}
}

func TestRemoveFailsWhenSchtasksFails(t *testing.T) {
	task, run := newTask(t)
	run.EXPECT().Run(mock.Anything, remove).Return("", assert.AnError).Once()

	assert.ErrorIs(t, task.Remove(context.Background()), assert.AnError)
}

func TestTaskIsAScheduler(t *testing.T) {
	var s scheduler.Scheduler = Task{}
	assert.Equal(t, "the scheduled task devtrack-daily", s.Name())
}
