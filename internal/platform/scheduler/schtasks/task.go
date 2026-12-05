package schtasks

import (
	"context"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/flockyn/devtrack/internal/platform/scheduler"
)

// name names the scheduled task.
const name = "devtrack-daily"

// Task schedules the daily run with a Windows scheduled task.
type Task struct {
	Dir   string           // where the definition is written for schtasks, the state directory
	Local *time.Location   // the zone Task Scheduler runs in; nil means time.Local
	Run   scheduler.Runner // runs schtasks
}

// Install creates the task from its definition, replacing an earlier one.
func (t Task) Install(ctx context.Context, s scheduler.Schedule) error {
	def, err := t.Definition(s, time.Now())
	if err != nil {
		return err
	}
	return t.register(ctx, name, def)
}

// register registers the task called task from its definition def, written to
// t.Dir for schtasks and deleted again, replacing an earlier one.
func (t Task) register(ctx context.Context, task string, def []byte) error {
	if err := os.MkdirAll(t.Dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", t.Dir, err)
	}
	path := filepath.Join(t.Dir, task+".xml")
	if err := os.WriteFile(path, utf16LE(def), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(path) }()
	return runSchtasks(ctx, t.Run, "/Create", "/XML", path, "/TN", task, "/F")
}

// utf16LE encodes b as UTF-16LE with a byte order mark, as schtasks writes it.
func utf16LE(b []byte) []byte {
	units := utf16.Encode([]rune(string(b)))
	out := make([]byte, 2, 2+2*len(units))
	out[0], out[1] = 0xFF, 0xFE
	for _, u := range units {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

// Installed reports whether the task exists. It looks for the task's name in
// the CSV task list, whose first column does not depend on the display language.
func (t Task) Installed(ctx context.Context) (bool, error) {
	return exists(ctx, t.Run, name)
}

// exists reports whether the task called task exists.
func exists(ctx context.Context, run scheduler.Runner, task string) (bool, error) {
	out, err := run.Run(ctx, scheduler.Command{Name: "schtasks", Args: []string{"/Query", "/FO", "CSV", "/NH"}})
	if err != nil {
		return false, err
	}
	r := csv.NewReader(strings.NewReader(out))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	rows, err := r.ReadAll()
	if err != nil {
		return false, fmt.Errorf("read the schtasks task list: %w", err)
	}
	for _, row := range rows {
		if row[0] == `\`+task {
			return true, nil
		}
	}
	return false, nil
}

func (t Task) schtasks(ctx context.Context, args ...string) error {
	return runSchtasks(ctx, t.Run, args...)
}

func runSchtasks(ctx context.Context, run scheduler.Runner, args ...string) error {
	_, err := run.Run(ctx, scheduler.Command{Name: "schtasks", Args: args})
	return err
}

// Remove deletes the task; it does nothing when there is none.
func (t Task) Remove(ctx context.Context) error {
	installed, err := t.Installed(ctx)
	if err != nil || !installed {
		return err
	}
	return t.schtasks(ctx, "/Delete", "/TN", name, "/F")
}

// Name says where the run is registered.
func (Task) Name() string { return "the scheduled task " + name }
