package report

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flockyn/devtrack/internal/diffs"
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

// Clock returns "09:00–12:00", one time when only one end is set or both
// are the same, or "".
func (r TimeRange) Clock() string {
	switch {
	case r.From != "" && r.To != "" && r.From != r.To:
		return r.From + "–" + r.To
	case r.From != "":
		return r.From
	default:
		return r.To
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
	State  string // merged, opened, pipeline failed, in progress, ...
}

// Task is a piece of repo work: a group of related branches and commits.
type Task struct {
	Title   string // falls back to Project, then Repo, when empty
	Repo    string // repo name or alias, also matched against Entry.Project
	Project string // the code host's project name; Repo when empty
	Time    TimeRange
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
	Diffs    []diffs.Record // the day's commit changes: context for the LLM, not rendered
}

// DayView is the data a day template renders. Its lists hold finished
// one-line Markdown snippets.
type DayView struct {
	Period
	Day      Day        // the raw data, for templates that need more
	Done     []Item     // tasks, meetings and work entries, in that order
	Work     []string   // top-level bullets in input order
	Meetings []string   // meetings without a project, in time order
	Tasks    []TaskView // repo tasks, with their changes, lines and meetings
	Blockers []string   // each with its time range in brackets, if any
	Next     []string   // each with its time range in brackets, if any

	BlockerLines []string // the blockers, each with its time after " · ", if any
	NextLines    []string // the next steps, each with its time after " · ", if any
}

// Item is a Done item: a title, its meta (project, status, request links
// and time, joined by " · ") and its sub-bullets.
type Item struct {
	Title string
	Meta  string
	Lines []string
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
		Done:     doneItems(d),
		Work:     entryStrings(d.Work),
		Blockers: entryStrings(d.Blockers),
		Next:     entryStrings(d.Next),

		BlockerLines: plainEntries(d.Blockers),
		NextLines:    plainEntries(d.Next),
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

// doneItems returns the day's tasks, its meetings in time order and its
// work entries as Done items.
func doneItems(d Day) []Item {
	items := make([]Item, 0, len(d.Tasks)+len(d.Meetings)+len(d.Work))
	for _, t := range d.Tasks {
		items = append(items, taskItem(t))
	}
	for _, m := range sortedByTime(d.Meetings) {
		items = append(items, Item{Title: m.Text, Meta: meta(m.Project, "meeting", m.Time.Clock())})
	}
	for _, w := range d.Work {
		items = append(items, Item{Title: w.Text, Meta: meta(w.Project, w.Time.Clock())})
	}
	return items
}

// taskItem returns a task as a Done item: its project, its distinct
// statuses, its request links and its time.
func taskItem(t Task) Item {
	project := cmp.Or(t.Project, t.Repo)
	title := cmp.Or(t.Title, project)
	var states, links []string
	for _, c := range t.Changes {
		if c.State != "" && !slices.Contains(states, c.State) {
			states = append(states, c.State)
		}
		if c.URL != "" {
			links = append(links, "["+changeLabel(c)+"]("+c.URL+")")
		}
	}
	return Item{
		Title: title,
		Meta:  meta(project, strings.Join(states, ", "), strings.Join(links, ", "), t.Time.Clock()),
		Lines: t.Lines,
	}
}

// changeLabel returns "#104" for a request, or the branch name.
func changeLabel(c Change) string {
	if c.Number > 0 {
		return "#" + strconv.Itoa(c.Number)
	}
	return c.Branch
}

// meta joins the parts that are not empty with " · ".
func meta(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), " · ")
}

// plainEntries returns each entry's text with its time after " · ", if any.
func plainEntries(entries []Entry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, meta(e.Text, e.Time.Clock()))
	}
	return out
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
	line := repo + "#" + strings.TrimPrefix(changeLabel(c), "#")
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
