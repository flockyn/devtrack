package diffs

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/flockyn/devtrack/internal/event"
)

// Pushed returns r as it may leave the workstation: without why its mode
// applied.
func (r Record) Pushed() Record {
	r.Why = ""
	return r
}

// Encode returns r as one JSON line, leaving <, > and & as they are, and
// no files as an empty list.
func Encode(r Record) []byte {
	if r.Files == nil {
		r.Files = []File{}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(r) // a Record always encodes
	return b.Bytes()
}

// Decode returns the version 1 records of a diffs file in order, a later one
// of a repo and SHA replacing the earlier in its place. It refuses a newer
// version.
func Decode(b []byte) ([]Record, error) {
	var out []Record
	for line := range strings.Lines(string(b)) {
		var r Record
		if json.Unmarshal([]byte(line), &r) != nil {
			continue
		}
		if r.V > Version {
			return nil, event.NewerVersion("diff record", r.V, Version)
		}
		if r.V != Version || r.Repo == "" || r.SHA == "" {
			continue
		}
		i := slices.IndexFunc(out, func(o Record) bool { return o.Repo == r.Repo && o.SHA == r.SHA })
		if i >= 0 {
			out[i] = r
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// Modes: how much of a commit's changes is recorded.
const (
	ModeOff   = "off"
	ModeStats = "stats"
	ModeLines = "lines"
)

// Version is the format version of a record.
const Version = 1

// Record is what is kept of one commit's changes.
type Record struct {
	V     int    `json:"v"`
	Repo  string `json:"repo"`
	SHA   string `json:"sha"`  // abbreviated to 7 characters
	Mode  string `json:"mode"` // stats or lines: what the record holds
	Body  string `json:"body"` // the commit message without its subject
	Files []File `json:"files"`
	Why   string `json:"why,omitempty"` // why the mode applied; kept on this machine only
}

// File is one changed file of a record.
type File struct {
	Path     string   `json:"path"`
	Add      int      `json:"add"`
	Del      int      `json:"del"`
	Comments *int     `json:"comments,omitempty"` // comment-only lines left out; set with hunks
	Skipped  string   `json:"skipped,omitempty"`  // why its lines were not kept
	Hunks    []string `json:"hunks,omitempty"`    // hunk headers and changed lines
}
