package tui

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/event"
)

// tallied is the order of the kinds the summary counts, with their plurals.
var tallied = []struct{ kind, one, many string }{
	{string(event.Commit), "commit", "commits"},
	{string(event.Merge), "merge", "merges"},
	{string(event.Push), "push", "pushes"},
	{string(event.Checkout), "checkout", "checkouts"},
	{string(event.Rewrite), "rewrite", "rewrites"},
	{collector.KindMeeting, "meeting", "meetings"},
	{collector.KindBlocker, "blocker", "blockers"},
	{collector.KindNext, "next step", "next steps"},
}

// summary is the day's number of entries, then each kind's but work's, with
// meetings as their total time when they have one.
func (s styles) summary(evs []event.Event) string {
	if len(evs) == 0 {
		return s.dim.Render("No entries on this day.")
	}
	counts, minutes := map[string]int{}, 0
	for _, e := range evs {
		counts[e.Label()]++
		if e.Kind == collector.KindMeeting {
			minutes += duration(e.TimeFrom, e.TimeTo)
		}
	}
	parts := []string{plural(len(evs), "entry", "entries")}
	for _, k := range tallied {
		n := counts[k.kind]
		if n == 0 {
			continue
		}
		label := plural(n, k.one, k.many)
		if k.kind == collector.KindMeeting && minutes > 0 {
			label = hours(minutes) + " meeting"
		}
		parts = append(parts, s.kind(k.kind).Render("●")+" "+label)
	}
	return strings.Join(parts, s.dim.Render(" · "))
}

// plural is n and the noun one or many to suit it.
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// duration is the minutes from one "HH:MM" to another, 0 when either is not one.
func duration(from, to string) int {
	start, err1 := time.Parse("15:04", from)
	end, err2 := time.Parse("15:04", to)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(end.Sub(start).Minutes())
}

// hours writes minutes as "1h", "1h30m" or "45m".
func hours(minutes int) string {
	h, m := minutes/60, minutes%60
	switch {
	case h == 0:
		return fmt.Sprintf("%dm", m)
	case m == 0:
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh%dm", h, m)
}

// defaultWidth is the width the view assumes until the terminal reports one.
const defaultWidth = 80

// width returns the terminal's width, or defaultWidth before it is known.
func (m Model) width() int {
	if m.cols > 0 {
		return m.cols
	}
	return defaultWidth
}

// dayName is Today, Yesterday, or else the open day's date as the strip
// writes it.
func (m Model) dayName() string {
	switch m.daysAgo() {
	case 0:
		return "Today"
	case 1:
		return "Yesterday"
	}
	return m.day.Format("Mon 02")
}

// header is the screen's first line: the open day's name and the open
// panel, crumb, on the left and the day strip on the right.
func (m Model) header(crumb string) string {
	sep := m.style.rule.Render(" › ")
	left := m.style.title.Render("devtrack") + sep + m.dayName()
	if crumb != "" {
		left += sep + crumb
	}
	right := m.strip()
	if lipgloss.Width(left)+1+lipgloss.Width(right) > m.width() {
		right = m.openDay()
	}
	return m.spread(left, right) + "\n\n"
}

// spread is left and right on one line as wide as the terminal, left cut
// to leave right its room.
func (m Model) spread(left, right string) string {
	left = cut(left, m.width()-lipgloss.Width(right)-1)
	gap := max(1, m.width()-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

// strip is the day before, the open day and, before today and once
// counted, the day after, each with its number of entries.
func (m Model) strip() string {
	day := func(offset, i int) string {
		n := count(m.counts[i])
		if m.countErr[i] != nil {
			n = "?"
		}
		return m.day.AddDate(0, 0, offset).Format("Mon 02") + " " + m.style.dim.Render(n)
	}
	strip := m.style.rule.Render("‹ ") + day(-1, 0) + "  " + m.openDay()
	if m.daysAgo() > 0 && m.counted[1] {
		strip += "  " + day(1, 1) + m.style.rule.Render("  ›")
	}
	return strip
}

// openDay is the open day and its number of entries, highlighted.
func (m Model) openDay() string {
	return m.style.title.Render("[" + m.day.Format("Mon 02") + " " + count(len(m.events)) + "]")
}

// count is n, or "–" for none.
func count(n int) string {
	if n > 0 {
		return strconv.Itoa(n)
	}
	return "–"
}

// look is how a row shows.
type look struct {
	width    int  // the row's width
	project  int  // the width of the project column
	source   bool // show the source column
	selected bool
	pending  bool // the quick-add entry not yet added, dimmed
}

// list is the day's rows, width wide, with the source column when source,
// and the quick-add entry dimmed at its place; sel is the selected row.
func (m Model) list(source bool, width int) (rows []string, sel int) {
	evs, at := m.events, -1
	sel = m.sel
	if pending, ok := m.pending(); ok {
		at = sort.Search(len(evs), func(i int) bool {
			return evs[i].When(m.day.Location()) > pending.When(m.day.Location())
		})
		evs = slices.Insert(slices.Clone(evs), at, pending)
		if at <= sel {
			sel++
		}
	}
	l := look{width: width, source: source && width >= sourceMin}
	for _, e := range evs {
		l.project = max(l.project, lipgloss.Width(project(e)))
	}
	room := width - rowFixed - textMin - 2
	if l.source {
		room -= 2 + sourceWidth
	}
	l.project = max(0, min(l.project, projectMax, room))
	for i, e := range evs {
		l.selected, l.pending = i == sel, i == at
		rows = append(rows, m.row(e, l))
	}
	return rows, sel
}

// window is the rows from start to end that show of n in room lines, sel
// among them, starting from m.top when it can; a line above or below says
// how many rows are hidden there. A room of 0 shows all.
func (m Model) window(n, sel, room int) (start, end int) {
	if room <= 0 || n <= room {
		return 0, n
	}
	room = max(room, 3)
	endFrom := func(start int) int {
		lines := room
		if start > 0 {
			lines--
		}
		if start+lines >= n {
			return n
		}
		return start + lines - 1
	}
	start = max(0, min(m.top, sel, n-1))
	for sel >= endFrom(start) {
		start++
	}
	return start, endFrom(start)
}

// project is the #project of a note, or the repo of a Git event.
func project(e event.Event) string {
	p := e.Project
	if e.Type != event.Note {
		p = e.Repo
	}
	if p == "" {
		return ""
	}
	return "#" + p
}

// Column widths of a row.
const (
	timeWidth   = 11
	kindWidth   = 10
	sourceWidth = 6
	rowFixed    = 2 + timeWidth + 2 + kindWidth + 2 // the bar, time and kind with their gaps
	projectMax  = 16                                // a longer project is cut
	textMin     = 12                                // the project column narrows to leave the text this
	sourceMin   = 70                                // a narrower row has no source column
)

// row is one entry: its time, kind, text, source and project, the selected
// one with an accent bar and a background across the width.
func (m Model) row(e event.Event, l look) string {
	s := m.style
	base := s.r.NewStyle()
	if l.selected {
		base = base.Background(colorSelect)
	}
	in := func(st lipgloss.Style, text string) string {
		if l.pending {
			st = s.dim
		}
		return st.Inherit(base).Render(text)
	}
	bar := in(base, "  ")
	if l.selected {
		bar = in(s.accent, "▌") + in(base, " ")
	}
	right := ""
	if l.source {
		src := "manual"
		switch {
		case l.pending:
			src = "new"
		case e.Type != event.Note:
			src = "git"
		}
		right += in(base, "  ") + in(s.dim, fmt.Sprintf("%-*s", sourceWidth, src))
	}
	if l.project > 0 {
		right += in(base, "  ") + in(s.accent, fmt.Sprintf("%*s", l.project, cut(project(e), l.project)))
	}
	text, meta := entryText(e)
	text, meta = fit(text, meta, max(0, l.width-rowFixed-lipgloss.Width(right)))
	middle := in(base, text)
	if meta != "" {
		middle += in(base, " ") + in(s.dim, meta)
	}
	pad := max(0, l.width-rowFixed-lipgloss.Width(right)-lipgloss.Width(middle))
	return bar + in(s.dim, fmt.Sprintf("%-*s", timeWidth, e.When(m.day.Location()))) + in(base, "  ") +
		in(s.kind(e.Label()), fmt.Sprintf("%-*s", kindWidth, "● "+e.Label())) + in(base, "  ") +
		middle + in(base, strings.Repeat(" ", pad)) + right
}

// entryText is a note's text, or a Git event's subject and its repo and
// branch to show dimmed after it.
func entryText(e event.Event) (text, meta string) {
	if e.Type == event.Note {
		return e.Text, ""
	}
	var where []string
	for _, s := range []string{e.Repo, e.Branch} {
		if s != "" {
			where = append(where, s)
		}
	}
	return e.Subject, strings.Join(where, " · ")
}

// fit cuts text, then meta after it, to width columns.
func fit(text, meta string, width int) (string, string) {
	if lipgloss.Width(text) > width {
		return cut(text, width), ""
	}
	if text == "" {
		return "", cut(meta, width)
	}
	if lipgloss.Width(text)+1+lipgloss.Width(meta) > width {
		meta = cut(meta, width-lipgloss.Width(text)-1)
	}
	return text, meta
}

// cut shortens s to width columns, ending in "…" when it is cut.
func cut(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	if width <= 0 {
		return ""
	}
	return strings.TrimRight(ansi.Truncate(s, width-1, ""), " ") + "…"
}

// selectedBox is the selected entry's text, kind, time and project in a box
// width wide, with what can be done to it; nothing on an empty day.
func (m Model) selectedBox(width int) string {
	if m.sel >= len(m.events) {
		return ""
	}
	s, e := m.style, m.events[m.sel]
	inner, sep := width-4, s.dim.Render(" · ")
	text, _ := entryText(e)
	about := ansi.Wordwrap(strings.Join([]string{text, s.kind(e.Label()).Render(e.Label()), e.When(m.day.Location())}, sep), inner, "")
	// The project, cut, ends the last line, or takes a line of its own.
	if p := project(e); p != "" {
		p = s.accent.Render(cut(p, min(projectMax, inner)))
		last := about[strings.LastIndex(about, "\n")+1:]
		if lipgloss.Width(last+sep+p) <= inner {
			about += sep + p
		} else {
			about += "\n" + p
		}
	}
	hint := s.dim.Render("Commits come from Git and are read-only.")
	if e.Type == event.Note {
		hint = "e" + s.dim.Render(" edit · ") + "d" + s.dim.Render(" delete")
	}
	box := s.r.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorRule).
		Padding(0, 1).Width(width - 2)
	return box.Render(about+"\n"+hint) + "\n"
}

// statusLine is the last outcome on the left, errors in the blocker colour,
// and with report whether the open day has been reported on the right.
func (m Model) statusLine(report bool) string {
	s := m.style
	left := m.note
	if strings.HasPrefix(left, errPrefix) {
		left = s.kind(collector.KindBlocker).Render(left)
	}
	right := m.reportedText()
	if !report || right == "" {
		return left
	}
	return m.spread(left, s.dim.Render(right))
}

// reportedDays is how many days before today the daily run's record of the
// reported days keeps.
const reportedDays = 7

// reportedText says when the open day was reported, with the day when that
// was on another, or "reported ?" when the record could not be read; ""
// for a day older than the record keeps.
func (m Model) reportedText() string {
	oldest := m.now().In(m.day.Location()).AddDate(0, 0, -reportedDays).Format(time.DateOnly)
	if m.day.Format(time.DateOnly) < oldest {
		return ""
	}
	if m.reportedErr != nil {
		return "reported ?"
	}
	if m.reported.IsZero() {
		return "not reported yet"
	}
	at := m.reported.In(m.day.Location())
	if at.Format(time.DateOnly) != m.day.Format(time.DateOnly) {
		return "reported " + at.Format("Mon 02 15:04")
	}
	return "reported " + at.Format("15:04")
}

// hints renders groups of keys, wrapping between groups, or between keys for
// a group wider than the terminal.
func (m Model) hints(groups [][][2]string) string {
	s := m.style
	var lines []string
	cur, width := "", m.width()
	add := func(piece, sep string) {
		switch {
		case cur == "":
			cur = piece
		case lipgloss.Width(cur+sep+piece) > width:
			lines, cur = append(lines, cur), piece
		default:
			cur += sep + piece
		}
	}
	for _, g := range groups {
		keys := make([]string, len(g))
		for i, k := range g {
			keys[i] = k[0] + " " + s.rule.Render(k[1])
		}
		if whole := strings.Join(keys, "  "); lipgloss.Width(whole) <= width {
			add(whole, s.rule.Render(" │ "))
			continue
		}
		for i, k := range keys {
			sep := "  "
			if i == 0 {
				sep = s.rule.Render(" │ ")
			}
			add(k, sep)
		}
	}
	return strings.Join(append(lines, cur), "\n") + "\n"
}

// View renders the current screen, checking what is open in the order the
// keys go to it.
func (m Model) View() string {
	switch {
	case m.formOnly && m.form == nil, m.settingsOnly && m.settings == nil:
		return ""
	case m.settings != nil:
		return m.settingsView()
	case m.formOnly:
		status := ""
		if m.note != "" {
			status = m.statusLine(false) + "\n"
		}
		return m.header(m.form.crumb()) + m.form.view() + "\n" + status + m.hints(formKeys)
	case m.panel == previewTitle && m.form == nil:
		return m.previewView()
	case m.panel != "" && m.form == nil:
		head, foot := m.panelFrame()
		text, room := m.panelText()
		shown, _ := m.scrollLines(text, m.scroll, room)
		return m.frame(screen{head, strings.Join(shown, "\n"), "", foot})
	}
	return m.listView()
}

// listView is the day's list with its summary, then the selected entry, the
// quick-add prompt or the form right above the status line and key hints.
func (m Model) listView() string {
	head, dock, foot := m.listFrame()
	rows, _ := m.listRows(true, m.width(), m.room(head, dock, foot))
	return m.frame(screen{head, strings.Join(rows, "\n"), dock, foot})
}

// listFrame is what shows around the list: the header, summary and rule
// above it, what is open under it, and the status line and key hints at the
// bottom. On a short terminal what is under it gives way first.
func (m Model) listFrame() (head, dock, foot string) {
	rule := m.style.rule.Render(strings.Repeat("─", m.width())) + "\n"
	crumb, keys, report := "", listKeys, true
	switch {
	case m.form != nil:
		crumb, keys, report = m.form.crumb(), formKeys, false
	case m.adding:
		crumb, keys = "Quick add", addKeys
	case m.delete:
		keys = deleteKeys
	}
	head = m.header(crumb) + m.style.summary(m.events) + "\n" + rule
	foot = "\n" + m.hints(keys)
	if m.form == nil || m.note != "" { // under the form the list gets an empty status line's room
		foot = "\n" + m.statusLine(report) + foot
	}
	short := func() bool { return m.height > 0 && m.room(head, dock, foot) < minListLines }
	switch {
	case m.form != nil:
		if dock = "\n" + m.form.view(); short() {
			dock = m.form.view()
		}
	case m.adding:
		if dock = "\n" + m.prompt() + "\n" + rule + m.parsePanel(); short() {
			dock = "\n" + m.prompt()
		}
	default:
		if dock = m.selectedBox(m.width()); dock != "" {
			dock = "\n" + dock
		}
		if short() {
			dock = ""
		}
	}
	return head, dock, foot
}

// minListLines is the fewest lines the list gets before the box about the
// selected entry makes way for it.
const minListLines = 3

// listRows is the list's rows, width wide and with the source column when
// source, that fit room with the selected one among them and markers of the
// hidden ones, and the first that shows.
func (m Model) listRows(source bool, width, room int) ([]string, int) {
	rows, sel := m.list(source, width)
	return m.scrolled(pane{lines: rows, sel: sel, top: m.top}, room)
}

// listTop is the first of the list's rows that shows, beside the preview
// when it is open there.
func (m Model) listTop() int {
	switch {
	case m.panel == "" || m.form != nil:
	case m.panel == previewTitle && m.width() >= splitWidth:
		_, room := m.panelText()
		_, top := m.listRows(false, m.leftWidth(), room)
		return top
	default:
		return m.top // the list does not show
	}
	head, dock, foot := m.listFrame()
	_, top := m.listRows(true, m.width(), m.room(head, dock, foot))
	return top
}

// panelFrame is what shows around the open panel's text.
func (m Model) panelFrame() (head, foot string) {
	if m.panel == previewTitle {
		return m.previewFrame()
	}
	return m.header(m.panel), "\n" + m.hints(panelKeys)
}

// panelText is the open panel's lines and how many the body has for them.
func (m Model) panelText() ([]string, int) {
	head, foot := m.panelFrame()
	if m.panel == previewTitle {
		return m.reportLines(m.reportWidth()), m.room(head, "", foot)
	}
	return splitLines(m.body), m.room(head, "", foot)
}
