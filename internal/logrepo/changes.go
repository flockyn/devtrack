package logrepo

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/event"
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
	Project  string `json:"project,omitempty"` // the project's name on the code host
	Role     string `json:"role,omitempty"`    // for the user's own requests: author, merger, closer or reviewer
	Approved bool   `json:"approved,omitempty"`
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
	if c == nil || len(c.Looked) == 0 {
		return nil
	}
	path := strings.TrimSuffix(r.store.Under(r.dir).Path(c.Day), ".jsonl") + ".changes.json"
	kept, err := keptChanges(path, c.Looked)
	if err != nil {
		return err
	}
	f := changesFile{V: changesVersion, Day: c.Day.Format(time.DateOnly), Changes: append(kept, c.Records...)}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("encode change records: %w", err)
	}
	return writeAtomic(path, append(b, '\n'))
}

// keptChanges returns the records in the file at path whose branch is not in
// looked; none when there is no file. It refuses a file of a newer version.
func keptChanges(path string, looked []host.Branch) ([]Change, error) {
	kept := []Change{}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return kept, nil
	}
	var old changesFile
	if err == nil {
		err = json.Unmarshal(b, &old)
	}
	if err == nil && old.V > changesVersion {
		err = event.NewerVersion("change records", old.V, changesVersion)
	}
	if err != nil {
		return nil, fmt.Errorf("read change records: %w", err)
	}
	for _, c := range old.Changes {
		if !slices.Contains(looked, host.Branch{Remote: c.Remote, Name: c.Branch}) {
			kept = append(kept, c)
		}
	}
	return kept, nil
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
