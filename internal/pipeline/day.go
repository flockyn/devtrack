package pipeline

import (
	"cmp"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/internal/report"
)

// BuildDay turns the day's events, less checkouts, and their changes into the
// day's report data: a repo's branches without a request are in progress,
// and a request the user only reviewed is a task of its own.
func BuildDay(day time.Time, evs []event.Event, changes []host.Change) report.Day {
	d := report.Day{Date: day}
	var repos []*repoWork
	for _, e := range evs {
		switch {
		case e.Type == event.Note:
			addNote(&d, e, day.Location())
		case e.Repo != "" && e.Type != event.Checkout:
			i := slices.IndexFunc(repos, func(r *repoWork) bool { return r.name == e.Repo })
			if i < 0 {
				repos = append(repos, &repoWork{name: e.Repo})
				i = len(repos) - 1
			}
			repos[i].add(e)
		}
	}
	names := repoOfRemote(evs)
	owner := make([]*repoWork, len(changes))
	for i, c := range changes {
		if c.Role != host.RoleReviewer {
			owner[i] = ownerOf(repos, names[c.Branch.Remote], c.URL)
		}
	}
	for _, r := range repos {
		t := report.Task{Repo: r.name, Time: r.clock(day.Location())}
		var titles, requested []string
		for i, c := range changes {
			if owner[i] == r {
				t.Changes = append(t.Changes, change(c))
				titles = appendNew(titles, c.Title)
				requested = appendNew(requested, c.Branch.Name)
				t.Project = cmp.Or(t.Project, c.Project)
			}
		}
		for _, b := range r.branches {
			if !slices.Contains(requested, b) {
				t.Changes = append(t.Changes, report.Change{Branch: b, State: "in progress"})
			}
		}
		t.Title, t.Lines = strings.Join(titles, "; "), r.subjects
		d.Tasks = append(d.Tasks, t)
	}
	for i, c := range changes {
		if owner[i] == nil {
			d.Tasks = append(d.Tasks, report.Task{Title: c.Title, Project: c.Project, Changes: []report.Change{change(c)}})
		}
	}
	return d
}

// addNote adds a manual entry to the list of its kind, timed by its range;
// work and meetings without one by when they were added in loc.
func addNote(d *report.Day, e event.Event, loc *time.Location) {
	entry := report.Entry{Text: e.Text, Time: report.TimeRange{From: e.TimeFrom, To: e.TimeTo}, Project: e.Project}
	if e.TimeFrom == "" && e.Kind != "blocker" && e.Kind != "next" {
		entry.Time.From = e.Time.In(loc).Format("15:04")
	}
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

// repoOfRemote maps each remote of evs to the repo of its first event: the
// repo a change looked up for that remote is recorded under.
func repoOfRemote(evs []event.Event) map[string]string {
	repos := map[string]string{}
	for _, e := range evs {
		if _, ok := repos[e.Remote]; !ok {
			repos[e.Remote] = e.Repo
		}
	}
	return repos
}

// ownerOf returns the repo named name, else the first repo whose remotes hold
// the request URL rawURL, or nil.
func ownerOf(repos []*repoWork, name, rawURL string) *repoWork {
	if i := slices.IndexFunc(repos, func(r *repoWork) bool { return r.name == name }); i >= 0 {
		return repos[i]
	}
	for _, r := range repos {
		if r.owns(rawURL) {
			return r
		}
	}
	return nil
}

// repoWork is what the day's Git events say about one repo.
type repoWork struct {
	name     string
	remotes  []string // host and path, such as "git.example.com/acme/app"
	branches []string
	subjects []string
	first    time.Time // the earliest Git event
	last     time.Time // the latest Git event
}

func (r *repoWork) add(e event.Event) {
	r.remotes = appendNew(r.remotes, remoteKey(e.Remote))
	r.branches = appendNew(r.branches, e.Branch)
	r.subjects = appendNew(r.subjects, e.Subject)
	if r.first.IsZero() || e.Time.Before(r.first) {
		r.first = e.Time
	}
	if e.Time.After(r.last) {
		r.last = e.Time
	}
}

// clock returns the time from the repo's first to its last Git event in
// loc, with one end only when both fall in the same minute.
func (r *repoWork) clock(loc *time.Location) report.TimeRange {
	from, to := r.first.In(loc).Format("15:04"), r.last.In(loc).Format("15:04")
	if from == to {
		to = ""
	}
	return report.TimeRange{From: from, To: to}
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

// change returns a request as a report change, its status in plain words:
// merged, waiting for review or closed, then checks passing or failing; a
// request the user only reviewed is reviewed or approved, whatever its state.
func change(c host.Change) report.Change {
	if c.Role == host.RoleReviewer {
		state := "reviewed"
		if c.Approved {
			state = "approved"
		}
		return report.Change{Number: c.Number, URL: c.URL, State: state}
	}
	state := c.State
	if c.State == "opened" || c.State == "open" {
		state = "waiting for review"
	}
	switch c.Pipeline {
	case "success":
		state += ", checks passing"
	case "failed", "failure":
		state += ", checks failing"
	}
	return report.Change{Number: c.Number, URL: c.URL, State: state}
}

// appendNew appends the values not yet in list and not empty.
func appendNew[T comparable](list []T, values ...T) []T {
	var empty T
	for _, v := range values {
		if v != empty && !slices.Contains(list, v) {
			list = append(list, v)
		}
	}
	return list
}
