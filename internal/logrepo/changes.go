package logrepo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/plugin/host"
)

// Changes are a day's change records from one lookup.
type Changes struct {
	Day     time.Time
	Looked  []host.Branch // the branches looked up; their earlier records are replaced
	Records []Change
}

// Change is the record of one merge or pull request.
type Change struct {
	Repo     string `json:"repo"`
	Remote   string `json:"remote"`
	Branch   string `json:"branch"`
	Number   int    `json:"number"`
	Title    string `json:"title"`
	State    string `json:"state"`
	URL      string `json:"url"`
	Pipeline string `json:"pipeline"`
}

// changesVersion is the format version of a change records file.
const changesVersion = 1

// changesFile is the content of a day's change records file.
type changesFile struct {
	V       int      `json:"v"`
	Day     string   `json:"day"`
	Changes []Change `json:"changes"`
}

// writeChanges writes the repo's Changes to the day's change records file.
func (r *Repo) writeChanges() error {
	c := r.Changes
	if c == nil {
		return nil
	}
	path := strings.TrimSuffix(r.store.Under(r.dir).Path(c.Day), ".jsonl") + ".changes.json"
	f := changesFile{V: changesVersion, Day: c.Day.Format(time.DateOnly), Changes: append([]Change{}, c.Records...)}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("encode change records: %w", err)
	}
	return writeAtomic(path, append(b, '\n'))
}

// writeAtomic replaces the file at path with b through a temporary file, so
// a reader never sees it half written.
func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", path, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".changes-*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(b)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
