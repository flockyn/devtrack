package event

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Version is the schema version written in every event's "v" field.
const Version = 1

// idLen is the number of hex characters kept from the id hash.
const idLen = 16

// Type is the kind of an event.
type Type string

// Event types: Git activity recorded by hooks, and manual notes with their
// corrections.
const (
	Commit      Type = "commit"
	Checkout    Type = "checkout"
	Merge       Type = "merge"
	Rewrite     Type = "rewrite"
	Push        Type = "push"
	Note        Type = "note"
	NoteRemoved Type = "note_removed"
	NoteUpdated Type = "note_updated"
)

// Validation errors returned by Event.Validate.
var (
	ErrUnknownType   = errors.New("unknown event type")
	ErrNoTime        = errors.New("event has no time")
	ErrNoText        = errors.New("note has no text")
	ErrNoTarget      = errors.New("correction has no target id")
	ErrNoTargetTime  = errors.New("correction has no target time")
	ErrWrongVersion  = errors.New("unsupported event version")
	ErrNewerVersion  = errors.New("newer than this devtrack reads")
	ErrNoID          = errors.New("event has no id")
	ErrNotCorrection = errors.New("not a note correction")
)

// Event is one line of the JSONL store: a Git event or a manual note.
type Event struct {
	V          int       `json:"v"`
	ID         string    `json:"id"`
	Type       Type      `json:"type"`
	Time       time.Time `json:"time"`             // with its zone offset
	Device     string    `json:"device,omitempty"` // machine that recorded it
	Repo       string    `json:"repo,omitempty"`   // repo alias
	Remote     string    `json:"remote,omitempty"` // remote URL without credentials
	Branch     string    `json:"branch,omitempty"`
	SHA        string    `json:"sha,omitempty"`
	Ref        string    `json:"ref,omitempty"`     // ref name, such as refs/heads/main
	Subject    string    `json:"subject,omitempty"` // first line of the commit message
	Author     string    `json:"author,omitempty"`  // author email
	Kind       string    `json:"kind,omitempty"`    // note kind: work, meeting, blocker or next
	Text       string    `json:"text,omitempty"`
	TimeFrom   string    `json:"time_from,omitempty"` // note time range, "HH:MM"
	TimeTo     string    `json:"time_to,omitempty"`
	Project    string    `json:"project,omitempty"`    // repo or alias a note belongs to
	Target     string    `json:"target,omitempty"`     // id of the note a correction changes
	TargetTime time.Time `json:"target_time,omitzero"` // time of that note
}

// NewerVersion returns ErrNewerVersion for a what of version got, newer than
// the version want that this build reads, asking to update devtrack.
func NewerVersion(what string, got, want int) error {
	return fmt.Errorf("%s version %d is %w (%d); update devtrack", what, got, ErrNewerVersion, want)
}

// Known reports whether t is one of the defined event types.
func (t Type) Known() bool {
	switch t {
	case Commit, Checkout, Merge, Rewrite, Push, Note, NoteRemoved, NoteUpdated:
		return true
	}
	return false
}

// IsCorrection reports whether t changes an earlier note.
func (t Type) IsCorrection() bool {
	return t == NoteRemoved || t == NoteUpdated
}

// ComputeID returns the deterministic id: a hash of the type, repo, SHA, ref,
// target, note kind and text, the time in UTC, and for a checkout its branch.
// Equal inputs always give equal ids.
func (e Event) ComputeID() string {
	parts := []string{
		string(e.Type), e.Repo, e.SHA, e.Ref, e.Target, e.Kind, e.Text,
		e.Time.UTC().Format(time.RFC3339Nano),
	}
	if e.Type == Checkout {
		parts = append(parts, e.Branch)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:idLen]
}

// Sealed returns e with the current Version and its computed id.
func (e Event) Sealed() Event {
	e.V, e.ID = Version, e.ComputeID()
	return e
}

// Validate reports why e cannot be stored, or nil.
func (e Event) Validate() error {
	switch {
	case e.V > Version:
		return NewerVersion("event", e.V, Version)
	case e.V != Version:
		return fmt.Errorf("%w: %d", ErrWrongVersion, e.V)
	case !e.Type.Known():
		return fmt.Errorf("%w: %q", ErrUnknownType, e.Type)
	case e.ID == "":
		return ErrNoID
	case e.Time.IsZero():
		return ErrNoTime
	case (e.Type == Note || e.Type == NoteUpdated) && e.Text == "":
		return ErrNoText
	case e.Type.IsCorrection() && e.Target == "":
		return ErrNoTarget
	case e.Type.IsCorrection() && e.TargetTime.IsZero():
		return ErrNoTargetTime
	}
	return nil
}

// FileTime returns the time that decides which day file holds e: the target's
// time for a correction, so it lands next to its note, else e.Time.
func (e Event) FileTime() time.Time {
	if e.Type.IsCorrection() {
		return e.TargetTime
	}
	return e.Time
}

// Remove returns a note_removed event for the note target, recorded at.
func Remove(target Event, at time.Time) Event {
	return Event{Type: NoteRemoved, Time: at, Target: target.ID, TargetTime: target.Time}.Sealed()
}

// Update returns a note_updated event that gives target the note fields of
// changed, recorded at.
func Update(target, changed Event, at time.Time) Event {
	return Event{
		Type: NoteUpdated, Time: at, Target: target.ID, TargetTime: target.Time,
		Kind: changed.Kind, Text: changed.Text, TimeFrom: changed.TimeFrom,
		TimeTo: changed.TimeTo, Project: changed.Project,
	}.Sealed()
}

// Apply returns the note e with the correction c applied. It returns false
// when c removes the note, and an error when c is not a correction.
func (e Event) Apply(c Event) (Event, bool, error) {
	switch c.Type {
	case NoteRemoved:
		return Event{}, false, nil
	case NoteUpdated:
		e.Kind, e.Text, e.TimeFrom, e.TimeTo, e.Project =
			c.Kind, c.Text, c.TimeFrom, c.TimeTo, c.Project
		return e, true, nil
	default:
		return e, true, fmt.Errorf("%w: %q", ErrNotCorrection, c.Type)
	}
}

// When returns a note's time range, or else the event's clock time in loc.
func (e Event) When(loc *time.Location) string {
	if e.TimeFrom != "" {
		return e.TimeFrom + "-" + e.TimeTo
	}
	return e.Time.In(loc).Format("15:04")
}

// Label returns a note's kind, or the type of a Git event.
func (e Event) Label() string {
	if e.Type == Note {
		return e.Kind
	}
	return string(e.Type)
}

// Describe returns a note's text and #project, or a Git event's repo,
// branch and subject.
func (e Event) Describe() string {
	if e.Type == Note {
		if e.Project != "" {
			return e.Text + " #" + e.Project
		}
		return e.Text
	}
	s := strings.TrimSpace(e.Repo + " " + e.Branch)
	if e.Subject != "" && s != "" {
		return s + ": " + e.Subject
	}
	return s + e.Subject
}
