package report

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// TimeRange is a local time span written as "HH:MM". Either end may be empty.
type TimeRange struct {
	From string
	To   string
}

// String returns "[09:00 - 12:00]", "[09:00]" when only one end is set, or ""
// when neither is.
func (r TimeRange) String() string {
	switch {
	case r.From != "" && r.To != "":
		return "[" + r.From + " - " + r.To + "]"
	case r.From != "":
		return "[" + r.From + "]"
	case r.To != "":
		return "[" + r.To + "]"
	default:
		return ""
	}
}

// Entry is a manual entry: work, a meeting, a blocker or a next step.
type Entry struct {
	Text    string
	Time    TimeRange
	Project string // repo name or alias; empty when not tied to a repo
}

// String returns the entry's text followed by its time range, if any.
func (e Entry) String() string {
	if t := e.Time.String(); t != "" {
		return e.Text + " " + t
	}
	return e.Text
}

// Change is a merge or pull request, or a branch without one, on a code host.
type Change struct {
	Number int    // request number; 0 for a plain branch
	Branch string // used as the label when Number is 0
	URL    string
	State  string // from data only: merged, opened, pipeline failed, in progress, ...
}

// Task is a piece of repo work: a group of related branches and commits.
type Task struct {
	Title   string // falls back to Repo when empty
	Repo    string // display name, also matched against Entry.Project
	Lines   []string
	Changes []Change
}

// Day is everything known about one day, before any summarizing.
type Day struct {
	Date     time.Time
	Work     []Entry
	Meetings []Entry
	Tasks    []Task
	Blockers []Entry
	Next     []Entry
}

// DayView is the data a day-section template renders. Lists hold finished
// one-line Markdown snippets so templates only decide where each kind goes.
type DayView struct {
	Period
	Day      Day        // the raw data, for templates that need more
	Work     []string   // top-level bullets in input order
	Meetings []string   // meetings without a project, in time order
	Tasks    []TaskView // repo tasks, with their changes, lines and meetings
	Blockers []string
	Next     []string
}

// TaskView is a task bullet and its sub-bullets.
type TaskView struct {
	Title string
	Lines []string
}

// HasItems reports whether the day has any work, meeting or task bullet.
func (v DayView) HasItems() bool {
	return len(v.Work) > 0 || len(v.Meetings) > 0 || len(v.Tasks) > 0
}

// View prepares the day for a template. Meetings without a project go to
// Meetings; a meeting with a project goes under the first task whose Repo
// matches it, or under a new task named after the project.
func (d Day) View() DayView {
	v := DayView{
		Period:   PeriodOf(d.Date),
		Day:      d,
		Work:     entryStrings(d.Work),
		Blockers: entryStrings(d.Blockers),
		Next:     entryStrings(d.Next),
	}
	tasks := make([]TaskView, 0, len(d.Tasks))
	repos := make([]string, 0, len(d.Tasks))
	for _, t := range d.Tasks {
		tasks = append(tasks, taskView(t))
		repos = append(repos, t.Repo)
	}
	for _, m := range sortedByTime(d.Meetings) {
		if m.Project == "" {
			v.Meetings = append(v.Meetings, m.String())
			continue
		}
		i := slices.IndexFunc(repos, func(r string) bool { return strings.EqualFold(r, m.Project) })
		if i < 0 {
			tasks = append(tasks, TaskView{Title: m.Project})
			repos = append(repos, m.Project)
			i = len(tasks) - 1
		}
		tasks[i].Lines = append(tasks[i].Lines, m.String())
	}
	v.Tasks = tasks
	return v
}

func taskView(t Task) TaskView {
	title := t.Title
	if title == "" {
		title = t.Repo
	}
	lines := make([]string, 0, len(t.Changes)+len(t.Lines))
	for _, c := range t.Changes {
		lines = append(lines, changeLine(t.Repo, c))
	}
	lines = append(lines, t.Lines...)
	return TaskView{Title: title, Lines: lines}
}

// changeLine returns "[repo#104](url) merged" or "[repo#branch](url) in progress".
func changeLine(repo string, c Change) string {
	label := c.Branch
	if c.Number > 0 {
		label = strconv.Itoa(c.Number)
	}
	line := repo + "#" + label
	if c.URL != "" {
		line = "[" + line + "](" + c.URL + ")"
	}
	if c.State != "" {
		line += " " + c.State
	}
	return line
}

func entryStrings(entries []Entry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.String())
	}
	return out
}

// sortedByTime returns a copy ordered by start time; entries without a start
// time keep their order after the timed ones.
func sortedByTime(entries []Entry) []Entry {
	out := slices.Clone(entries)
	slices.SortStableFunc(out, func(a, b Entry) int {
		switch {
		case a.Time.From == b.Time.From:
			return 0
		case a.Time.From == "":
			return 1
		case b.Time.From == "":
			return -1
		default:
			return strings.Compare(a.Time.From, b.Time.From)
		}
	})
	return out
}
