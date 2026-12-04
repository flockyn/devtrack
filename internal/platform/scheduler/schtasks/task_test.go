package schtasks

import (
	"context"
	"encoding/binary"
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
	list   = schtasks("/Query", "/FO", "CSV", "/NH")
	remove = schtasks("/Delete", "/TN", "devtrack-daily", "/F")
	listed = "\"\\devtrack-daily\",\"07.12.2026 17:00:00\",\"Bereit\"\r\n"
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

func TestInstalledListsTheTasks(t *testing.T) {
	for name, tt := range map[string]struct {
		listing string
		want    bool
	}{
		"listed":     {"\"\\Microsoft\\Office\\Update\",\"N/A\",\"Ready\"\r\n\"\\devtrack-daily\",\"07.12.2026 17:00:00\",\"Bereit\"\r\n", true},
		"not listed": {"\"\\devtrack-daily-old\",\"N/D\",\"Pronto\"\r\n\"\\Planificador\\devtrack-daily\",\"N/D\",\"Listo\"\r\n\"Nom\",\"devtrack-daily\",\"Prêt\"\r\n", false},
		"empty":      {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			task, run := newTask(t)
			run.EXPECT().Run(mock.Anything, list).Return(tt.listing, nil).Once()
			installed, err := task.Installed(context.Background())
			require.NoError(t, err)
			assert.Equal(t, tt.want, installed)
		})
	}
}

func TestInstalledFailsWhenTheListingFails(t *testing.T) {
	task, run := newTask(t)
	run.EXPECT().Run(mock.Anything, list).Return("", assert.AnError).Once()
	_, err := task.Installed(context.Background())
	assert.ErrorIs(t, err, assert.AnError)
}

func TestRemoveDeletesAnInstalledTask(t *testing.T) {
	task, run := newTask(t)
	run.EXPECT().Run(mock.Anything, list).Return(listed, nil).Once()
	run.EXPECT().Run(mock.Anything, remove).Return("SUCCESS: The scheduled task \"devtrack-daily\" was successfully deleted.\n", nil).Once()
	assert.NoError(t, task.Remove(context.Background()))
}

func TestRemoveSkipsAMissingTask(t *testing.T) {
	task, run := newTask(t)
	run.EXPECT().Run(mock.Anything, list).Return("\"\\Microsoft\\Office\\Update\",\"N/D\",\"Pronto\"\r\n", nil).Once()
	assert.NoError(t, task.Remove(context.Background()))
}

func TestRemoveFailsWhenTheListingFails(t *testing.T) {
	task, run := newTask(t)
	run.EXPECT().Run(mock.Anything, list).Return("", assert.AnError).Once()
	assert.ErrorIs(t, task.Remove(context.Background()), assert.AnError)
}

func TestRemoveFailsWhenSchtasksFails(t *testing.T) {
	task, run := newTask(t)
	run.EXPECT().Run(mock.Anything, list).Return(listed, nil).Once()
	run.EXPECT().Run(mock.Anything, remove).Return("", assert.AnError).Once()
	assert.ErrorIs(t, task.Remove(context.Background()), assert.AnError)
}

func TestTaskIsAScheduler(t *testing.T) {
	var s scheduler.Scheduler = Task{}
	assert.Equal(t, "the scheduled task devtrack-daily", s.Name())
}
