package diffs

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
