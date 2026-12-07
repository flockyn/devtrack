package pipeline

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/internal/report"
)

// BuildDay turns the day's events and the changes found for them into the
// data of the day's report section. Checkouts, which older versions
// recorded, are left out.
func BuildDay(day time.Time, evs []event.Event, changes []host.Change) report.Day {
	d := report.Day{Date: day}
	var repos []*repoWork
	for _, e := range evs {
		switch {
		case e.Type == event.Note:
			addNote(&d, e)
		case e.Repo != "" && e.Type != event.Checkout:
			i := slices.IndexFunc(repos, func(r *repoWork) bool { return r.name == e.Repo })
			if i < 0 {
				repos = append(repos, &repoWork{name: e.Repo})
				i = len(repos) - 1
			}
			repos[i].add(e)
		}
	}
	owner := make([]*repoWork, len(changes))
	for i, c := range changes {
		owner[i] = ownerOf(repos, c)
	}
	for _, r := range repos {
		t := report.Task{Repo: r.name}
		var titles []string
		for i, c := range changes {
			if owner[i] == r {
				t.Changes = append(t.Changes, change(c))
				titles = appendNew(titles, c.Title)
			}
		}
		if len(t.Changes) == 0 {
			for _, b := range r.branches {
				t.Changes = append(t.Changes, report.Change{Branch: b, State: "in progress"})
			}
		}
		t.Lines = appendNew(titles, r.subjects...)
		d.Tasks = append(d.Tasks, t)
	}
	for i, c := range changes {
		if owner[i] == nil {
			d.Tasks = append(d.Tasks, report.Task{Title: c.Title, Changes: []report.Change{change(c)}})
		}
	}
	return d
}

// addNote adds a manual entry to the list of its kind.
func addNote(d *report.Day, e event.Event) {
	entry := report.Entry{Text: e.Text, Time: report.TimeRange{From: e.TimeFrom, To: e.TimeTo}, Project: e.Project}
	switch e.Kind {
	case "meeting":
		d.Meetings = append(d.Meetings, entry)
	case "blocker":
		d.Blockers = append(d.Blockers, entry)
	case "next":
		d.Next = append(d.Next, entry)
	default:
		d.Work = append(d.Work, entry)
	}
}

// ownerOf returns the repo whose events have the remote c was looked up for,
// else the first repo whose remotes hold its URL, or nil.
func ownerOf(repos []*repoWork, c host.Change) *repoWork {
	for _, r := range repos {
		if c.Branch.Remote != "" && slices.Contains(r.lookups, c.Branch.Remote) {
			return r
		}
	}
	for _, r := range repos {
		if r.owns(c.URL) {
			return r
		}
	}
	return nil
}

// repoWork is what the day's Git events say about one repo.
type repoWork struct {
	name     string
	remotes  []string // host and path, such as "git.example.com/acme/app"
	lookups  []string // the remotes as the events have them, which lookups use
	branches []string
	subjects []string
}

func (r *repoWork) add(e event.Event) {
	r.remotes = appendNew(r.remotes, remoteKey(e.Remote))
	r.lookups = appendNew(r.lookups, e.Remote)
	r.branches = appendNew(r.branches, e.Branch)
	r.subjects = appendNew(r.subjects, e.Subject)
}

// owns reports whether the web URL of a request is in one of the repo's remotes.
func (r *repoWork) owns(rawURL string) bool {
	k := remoteKey(rawURL)
	return slices.ContainsFunc(r.remotes, func(remote string) bool { return strings.HasPrefix(k, remote+"/") })
}

// remoteKey returns the lower-case host and path of a remote or web URL,
// without user, port and ".git": git@host:org/app.git gives host/org/app.
func remoteKey(raw string) string {
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		user, rest, ok := strings.Cut(raw, "@")
		if !ok {
			rest = user
		}
		raw = "ssh://" + strings.Replace(rest, ":", "/", 1)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname() + strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git"))
}

// change returns a request as a report change, with its status from the data.
func change(c host.Change) report.Change {
	state := c.State
	switch c.Pipeline {
	case "":
	case "success":
		state += ", checks passed"
	case "failed", "failure":
		state += ", checks failed"
	default:
		state += ", checks " + c.Pipeline
	}
	return report.Change{Number: c.Number, URL: c.URL, State: state}
}

// appendNew appends the values not yet in list and not empty.
func appendNew(list []string, values ...string) []string {
	for _, v := range values {
		if v != "" && !slices.Contains(list, v) {
			list = append(list, v)
		}
	}
	return list
}
