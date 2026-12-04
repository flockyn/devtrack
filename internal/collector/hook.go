package collector

import (
	"context"
	"io"
	"time"

	"github.com/flockyn/devtrack/internal/event"
)

// Hook is one run of a Git hook: its name, arguments and standard input.
type Hook struct {
	Name  string
	Args  []string
	Stdin io.Reader
}

// Capturer turns hook runs into events for the repositories and identities in Scope.
type Capturer struct {
	Scope  Scope
	Redact *Redactor
	Loc    *time.Location   // zone of the recorded times
	Now    func() time.Time // time of events that have no commit time
}

// Capture returns the events hook h records in the repository at dir, or none
// when the hook, the repository or the identity is not tracked.
func (c Capturer) Capture(_ context.Context, _ string, _ Hook) ([]event.Event, error) {
	return nil, nil
}
