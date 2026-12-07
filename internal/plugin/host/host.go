package host

import (
	"context"
	"time"
)

// Change is a merge or pull request on a code host.
type Change struct {
	Number   int
	Title    string
	State    string // such as opened, merged or closed
	URL      string
	Pipeline string // pipeline or check status; empty when there is none
	Project  string // the name of the project or repository it belongs to
	Branch   Branch // the branch it was looked up for; for Mine, its source branch on the project's remote
	Role     string // for Mine, the most significant thing the user did on the day: a Role constant
	Approved bool   // for Mine, the user's review on the day approved it
}

// What the token's user did on a request, most significant first.
const (
	RoleAuthor   = "author"
	RoleMerger   = "merger"
	RoleCloser   = "closer"
	RoleReviewer = "reviewer"
)

// Branch is a branch name and the remote URL it was pushed to.
type Branch struct {
	Remote string // without credentials
	Name   string
}

// Day is a calendar day in a location, from its midnight up to the next.
type Day struct {
	Start, End time.Time
}

// DayOf returns the day that t falls on, in t's location.
func DayOf(t time.Time) Day {
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return Day{Start: start, End: start.AddDate(0, 0, 1)}
}

// Holds reports whether t is set and within the day.
func (d Day) Holds(t *time.Time) bool {
	return t != nil && !t.Before(d.Start) && t.Before(d.End)
}

// Host looks up merge and pull requests on a code host.
type Host interface {
	// Owns reports whether remote points to a repository on this host.
	Owns(remote string) bool
	// Changes returns the requests for branches updated on day, in its location, or later.
	Changes(ctx context.Context, day time.Time, branches []Branch) ([]Change, error)
	// Mine returns the requests the token's user opened, merged, closed,
	// reviewed or approved on day, in its location, each with its Role.
	Mine(ctx context.Context, day time.Time) ([]Change, error)
}
