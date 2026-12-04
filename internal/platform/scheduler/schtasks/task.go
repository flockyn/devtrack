package schtasks

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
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
	if err := os.MkdirAll(t.Dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", t.Dir, err)
	}
	path := filepath.Join(t.Dir, name+".xml")
	if err := os.WriteFile(path, utf16LE(def), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(path) }()
	_, err = t.Run.Run(ctx, scheduler.Command{Name: "schtasks", Args: []string{"/Create", "/XML", path, "/TN", name, "/F"}})
	return err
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
