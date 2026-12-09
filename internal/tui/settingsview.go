package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/config"
)

// Settings' layout: the sections pane's width and the widest key label.
const (
	sectionsWidth = 18
	labelMax      = 18
)

// minPaneLines is the fewest lines the keys get before the box about the
// selected key makes way for them.
const minPaneLines = 4

// A dialog's box is at most dialogMax wide and leaves at least dialogGutter
// columns each side.
const (
	dialogMax    = 100
	dialogGutter = 2
)

// settingsView is Settings: the header, the sections beside the selected
// one's keys with a box about the selected key under them, or the open dialog
// centred over both, then the status line and the key hints.
func (m Model) settingsView() string {
	s := m.settings
	head := m.settingsHeader()
	foot := "\n" + m.settingsStatus() + "\n" + m.hints(s.hints())
	room := m.room(head, "", foot)
	if s.dialog == noDialog {
		return m.frame(screen{head, m.settingsPanes(room, true), "", foot})
	}
	return m.frame(screen{head, m.withDialog(m.settingsPanes(room, false), room), "", foot})
}

// withDialog is body, room lines tall, with the open dialog's box over its
// middle lines; after it when room is 0.
func (m Model) withDialog(body string, room int) string {
	width := max(1, min(m.width()-2*dialogGutter, dialogMax))
	box := splitLines(m.settingsBox(width, room))
	if room <= 0 {
		return body + strings.Join(box, "\n") + "\n"
	}
	lines, at, left := splitLines(body), max(0, (room-len(box))/2), (m.width()-width)/2
	margin := min(1, left) // a blank column each side sets the box apart
	for i, b := range box {
		if at+i < len(lines) {
			l := lines[at+i]
			var before, after string
			if left > dialogGutter { // the gutter alone would show only a stray mark of the panes
				before, after = ansi.Truncate(l, left-margin, ""), ansi.TruncateLeft(l, left+width+margin, "")
			}
			before += strings.Repeat(" ", left-lipgloss.Width(before))
			lines[at+i] = before + b + strings.Repeat(" ", margin) + after
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// settingsHeader is "devtrack › Settings › <section>", with the open entry,
// and the file's path on the right.
func (m Model) settingsHeader() string {
	s := m.settings
	sep := m.style.rule.Render(" › ")
	left := m.style.title.Render("devtrack") + sep + "Settings" + sep + s.groups[s.group].Name
	if s.entry != "" {
		left += sep + entryName(s.doc, s.list(), s.entry)
	}
	right := cut(s.path, m.width()-lipgloss.Width(left)-2)
	if lipgloss.Width(right) < 12 {
		right = ""
	}
	return m.spread(left, m.style.dim.Render(right)) + "\n\n"
}

// settingsPanes is the sections beside the keys, room lines tall, each
// scrolled to keep its selected line in view; with describe, the box about
// the selected key ends the keys pane while it leaves the keys minPaneLines.
func (m Model) settingsPanes(room int, describe bool) string {
	s := m.settings
	width := m.width() - sectionsWidth - 3
	keys, sel := m.keyLines(width)
	var box []string
	if describe {
		box = splitLines(m.settingsBox(width, 0))
	}
	keysRoom := room - len(box)
	if room > 0 && keysRoom < minPaneLines {
		box, keysRoom = nil, room
	}
	var left, right []string
	left, s.sectionsTop = m.scrolled(pane{lines: m.sectionLines(), sel: s.group + 1, top: s.sectionsTop}, room)
	right, s.top = m.scrolled(pane{lines: keys, sel: sel, top: s.top}, max(0, keysRoom))
	if room > 0 {
		left, right = padTo(left, room), padTo(right, keysRoom)
	}
	return m.style.sideBySide(left, append(right, box...), sectionsWidth)
}

// pane is a pane's lines, the selected one and the first that showed.
type pane struct {
	lines    []string
	sel, top int
}

// scrolled is p's lines that fit room, the selected one among them, with a
// line, counted in room, that says how many are hidden above or below, and
// the first shown. Under 3 lines there is no room for those.
func (m Model) scrolled(p pane, room int) ([]string, int) {
	n := len(p.lines)
	if room <= 0 || n <= room {
		return p.lines, 0
	}
	if room < 3 {
		start := max(0, min(max(p.top, p.sel-room+1), p.sel, n-room))
		return p.lines[start : start+room], start
	}
	start, end := Model{top: p.top}.window(n, p.sel, room)
	shown := slices.Clone(p.lines[start:end])
	if start > 0 {
		shown = append([]string{m.style.dim.Render(fmt.Sprintf("  ↑ %d more", start))}, shown...)
	}
	if end < n {
		shown = append(shown, m.style.dim.Render(fmt.Sprintf("  ↓ %d more", n-end)))
	}
	return shown, start
}

// sectionLines is the sections pane: each section with its entries or
// LLM, and whether it has changes or problems.
func (m Model) sectionLines() []string {
	s, st := m.settings, m.style
	lines := []string{st.dim.Render("Sections")}
	for i, g := range s.groups {
		name := g.Name
		if i == s.group {
			name = st.accent.Render("▌") + " " + st.title.Render(name)
		} else {
			name = "  " + name
		}
		if extra := s.groupExtra(g); extra != "" {
			name += " " + st.dim.Render(extra)
		}
		changed, problems := s.groupState(g)
		if changed {
			name += " " + st.accent.Render("●")
		}
		if problems > 0 {
			name += " " + st.kind(collector.KindBlocker).Render(fmt.Sprintf("✗ %d", problems))
		}
		lines = append(lines, cut(name, sectionsWidth))
	}
	return lines
}

// groupExtra is the number of a list's entries, or the LLM's provider.
func (s *settings) groupExtra(g config.Group) string {
	switch l := g.List; {
	case l == nil:
		return ""
	case l.Single:
		return s.text(l.Table + "." + l.Kind.Selector())
	case s.doc.Entries(l.Table) > 0 && len(g.Fields) == 0:
		return fmt.Sprint(s.doc.Entries(l.Table))
	}
	return ""
}

// groupState reports whether a key of g changed and how many problems
// its keys have.
func (s *settings) groupState(g config.Group) (changed bool, problems int) {
	paths := make([]string, 0, len(g.Fields)+1)
	for _, f := range g.Fields {
		paths = append(paths, f.Path)
	}
	if g.List != nil {
		paths = append(paths, g.List.Table)
	}
	for _, p := range paths {
		if _, ok := s.changedAt(p); ok {
			changed = true
		}
		problems += len(s.problemsAt(p))
	}
	return changed, problems
}

// keyLines is the keys pane width wide: a title, then a line per row with
// its problems under it, and the index of the selected row's line.
func (m Model) keyLines(width int) (lines []string, sel int) {
	s, st := m.settings, m.style
	g := s.groups[s.group]
	title := strings.ToUpper(g.Name) + st.dim.Render(" · "+g.About)
	if s.entry != "" {
		title = strings.ToUpper(entryName(s.doc, s.list(), s.entry)) + st.dim.Render(" · "+s.entry)
	}
	lines = append(lines, cut(title, width))
	for _, p := range s.problems {
		if s.entry != "" && p.Key == s.entry {
			lines = append(lines, cut(st.kind(collector.KindBlocker).Render("✗ "+p.Message), width))
		}
	}
	items := s.items()
	labelWidth := 0
	for _, it := range items {
		labelWidth = max(labelWidth, lipgloss.Width(rowLabel(it)))
	}
	labelWidth = min(labelWidth, labelMax)
	for i, it := range items {
		if i == s.row {
			sel = len(lines)
		}
		lines = append(lines, m.keyRow(it, rowLook{selected: i == s.row, label: labelWidth, width: width})...)
	}
	return lines, sel
}

// rowLabel is a row's label, a required key's marked with *.
func rowLabel(it item) string {
	if it.field.Required {
		return it.label + " *"
	}
	return it.label
}

// rowLook is how a row of the keys pane shows.
type rowLook struct {
	selected     bool
	label, width int // the widths of the label column and of the row
}

// keyRow is a row's line, cut to its width, then its editor's lines and
// its problems.
func (m Model) keyRow(it item, look rowLook) []string {
	s, st := m.settings, m.style
	selected, labelWidth, width := look.selected, look.label, look.width
	bar := "  "
	if selected {
		bar = st.accent.Render("▌") + " "
	}
	if it.add {
		return []string{cut(bar+st.accent.Render(it.label), width)}
	}
	label := fmt.Sprintf("%-*s", labelWidth, cut(rowLabel(it), labelWidth))
	indent := strings.Repeat(" ", 2+labelWidth+2)
	value, tag := m.rowValue(it)
	var below []string
	if e := s.edit; selected && e != nil {
		tag = ""
		value, below = m.editorLines(width - len(indent))
	}
	path := it.field.Path
	if it.entry != "" {
		path = it.entry
	}
	marker := ""
	if _, ok := s.changedAt(path); ok {
		marker = " " + st.accent.Render("●")
	}
	room := width - lipgloss.Width(bar+label+"  "+marker)
	if lipgloss.Width(value+tag) <= room {
		value += tag
	}
	lines := []string{cut(bar+label+"  "+cut(value, room)+marker, width)}
	for _, l := range below {
		lines = append(lines, cut(indent+l, width))
	}
	for _, p := range s.problemsAt(path) {
		lines = append(lines, cut(indent+st.kind(collector.KindBlocker).Render("✗ "+p.Message), width))
	}
	if note, set := s.envNote(s.text(path)); it.field.Type == config.TypeSecret && note != "" && !set {
		lines = append(lines, cut(indent+st.accent.Render("! "+note), width))
	}
	return lines
}

// rowValue is a row's value: an entry's summary, or a key's value, or its
// default dimmed when it is unset, with a tag that says so where it fits.
func (m Model) rowValue(it item) (value, tag string) {
	s, st := m.settings, m.style
	if it.entry != "" {
		return st.dim.Render(s.entrySummary(it.entry)), ""
	}
	f := it.field
	if v, ok := s.doc.Value(f.Path); ok {
		return m.formatValue(f, v, false), ""
	}
	switch {
	case f.Default != nil:
		return m.formatValue(f, f.Default, true), st.dim.Render("  default")
	case f.DefaultText != "":
		return st.dim.Render(f.DefaultText), ""
	}
	return st.dim.Render("not set"), ""
}

// entrySummary is what tells an entry apart: its first address, path or
// host, safe to show.
func (s *settings) entrySummary(path string) string {
	for _, k := range []string{"url", "path", "host", "folder", "chat_id", "model"} {
		if v, ok := s.doc.Value(path + "." + k); ok {
			return config.MaskValue(config.TypeString, fmt.Sprint(v))
		}
	}
	return ""
}

// formatValue shows v by f's type, dimmed when it is a default.
func (m Model) formatValue(f config.Field, v any, dim bool) string {
	st := m.style
	on, off := st.accent, st.dim
	if dim {
		on = st.dim
	}
	switch f.Type {
	case config.TypeBool:
		if v == true {
			return on.Render("[x] on")
		}
		return off.Render("[ ] off")
	case config.TypeChoice, config.TypeChoices:
		picked := asStrings(v)
		if s, ok := v.(string); ok {
			picked = []string{s}
		}
		return st.choices(f.Choices, picked, dim)
	}
	text := plainValue(f, v, true)
	if list, ok := v.([]any); ok {
		if len(list) == 0 {
			return st.dim.Render("none")
		}
		text = strings.Trim(text, "[]")
	}
	if _, ok := v.(map[string]any); ok {
		text = strings.Trim(text, "{}")
	}
	if dim {
		return st.dim.Render(text)
	}
	return text
}

// choices is every choice, the picked ones in brackets, and any picked
// value that is no choice after them.
func (st styles) choices(choices, picked []string, dim bool) string {
	on := st.accent
	if dim {
		on = st.dim
	}
	parts := make([]string, 0, len(choices))
	for _, c := range choices {
		if slices.Contains(picked, c) {
			parts = append(parts, on.Render("["+c+"]"))
		} else {
			parts = append(parts, st.dim.Render(c))
		}
	}
	for _, p := range picked {
		if !slices.Contains(choices, p) {
			parts = append(parts, st.kind(collector.KindBlocker).Render("["+p+"]"))
		}
	}
	return strings.Join(parts, " ")
}

// editorLines is the open editor in place of the value, and its lines
// under the row, width wide.
func (m Model) editorLines(width int) (value string, below []string) {
	e, st := m.settings.edit, m.style
	if e.picks != nil {
		parts := make([]string, len(e.picks))
		for i, c := range e.field.Choices {
			text := c
			if e.picks[i] {
				text = "[" + c + "]"
			}
			if i == e.at {
				text = st.accent.Render("›") + st.title.Render(text)
			}
			parts[i] = text
		}
		return strings.Join(parts, " "), nil
	}
	if !e.lined() {
		e.input.Width = max(1, width-1)
		in := e.input
		if masked := maskPassword(in.Value()); masked != in.Value() {
			in.SetValue(masked) // as long as the text, so the cursor stays put
		}
		return in.View(), nil
	}
	value = st.dim.Render(plural(len(e.lines), "line", "lines"))
	for i, l := range e.lines {
		mark := "  "
		if i == e.line && (!e.typing || !e.adding) {
			mark = st.accent.Render("› ")
		}
		if i == e.line && e.typing && !e.adding {
			e.input.Width = max(1, width-3)
			l = e.input.View()
		}
		below = append(below, mark+l)
		if i == e.line && e.typing && e.adding {
			below = append(below, m.addLine(width))
		}
	}
	if len(e.lines) == 0 && e.typing {
		below = append(below, m.addLine(width))
	}
	return value, below
}

// addLine is the input of a new line.
func (m Model) addLine(width int) string {
	e := m.settings.edit
	e.input.Width = max(1, width-3)
	return m.style.accent.Render("+ ") + e.input.View()
}

// settingsBox is a box about the selected row, or the open dialog, at
// most limit lines tall when limit is above 0; none when that is too few.
func (m Model) settingsBox(width, limit int) string {
	s := m.settings
	inner := width - 4
	var text string
	switch s.dialog {
	case noDialog:
		text = m.describe()
	default:
		text = m.dialogText()
	}
	text = ansi.Wrap(text, inner, "")
	if limit > 0 {
		if limit < 3 {
			return ""
		}
		if lines := strings.Split(text, "\n"); len(lines) > limit-2 {
			text = strings.Join(lines[:limit-2], "\n")
		}
	}
	box := m.style.r.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorRule).
		Padding(0, 1).Width(width - 2)
	return box.Render(text) + "\n"
}

// describe is the selected row's path, description and state.
func (m Model) describe() string {
	s, st := m.settings, m.style
	it, ok := s.selected()
	switch {
	case !ok:
		return ""
	case it.add:
		return fmt.Sprintf("Add a %s: enter or a, then pick its kind.", s.list().Noun)
	case it.entry != "":
		return st.accent.Render(it.entry) + st.dim.Render(" · "+entryName(s.doc, s.list(), it.entry)) +
			"\n" + st.dim.Render("enter opens it · D removes it")
	}
	f := it.field
	lines := []string{st.accent.Render(f.Path), f.About}
	if c, ok := s.changedAt(f.Path); ok && s.edit == nil {
		lines = append(lines, st.dim.Render("was "+c.before))
	}
	if _, set := s.doc.Value(f.Path); !set && f.Default != nil {
		lines = append(lines, st.dim.Render("Not set: the default applies."))
	}
	if f.Install {
		lines = append(lines, st.dim.Render("Takes effect after devtrack install, which Settings offers to run when you save."))
	}
	if s.edit != nil && s.edit.typing {
		lines = append(lines, m.typedNotes(f)...)
	}
	return strings.Join(lines, "\n")
}

// typedNotes are the problems of the typed value, and for a secret how to
// set it and whether its variable is set.
func (m Model) typedNotes(f config.Field) []string {
	s, st := m.settings, m.style
	var lines []string
	if f.Type == config.TypeSecret {
		lines = append(lines, st.dim.Render("Type a new value, or env:NAME to read it from the environment. The current value is never shown."))
		if note, set := s.envNote(s.edit.input.Value()); note != "" {
			if set {
				lines = append(lines, st.accent.Render("✓ "+note))
			} else {
				lines = append(lines, st.kind(collector.KindBlocker).Render("✗ "+note))
			}
		}
	}
	for _, p := range s.edit.problems {
		lines = append(lines, st.kind(collector.KindBlocker).Render("✗ "+p))
	}
	return lines
}

// dialogText is what the open dialog says.
func (m Model) dialogText() string {
	s, st := m.settings, m.style
	switch s.dialog {
	case addDialog:
		names := config.Names(s.list().Kind)
		return fmt.Sprintf("Add a %s of kind:\n%s", s.list().Noun, st.choices(names, names[s.pick:s.pick+1], false))
	case leaveDialog:
		lines := []string{st.title.Render(plural(s.unsaved(), "unsaved change", "unsaved changes"))}
		for _, c := range s.changes {
			lines = append(lines, c.path+"  "+st.dim.Render(c.before)+" → "+c.after)
		}
		return strings.Join(append(lines, st.dim.Render("s save and leave · d discard · esc stay")), "\n")
	case overwriteDialog:
		return st.title.Render("The file changed on disk since Settings opened it.") + "\n" +
			st.dim.Render("y overwrites it with your changes · any other key keeps the file on disk")
	case refusedDialog:
		return m.refusedText()
	case savedDialog:
		return m.savedText()
	case installDialog:
		return strings.TrimRight(s.output, "\n")
	}
	return ""
}

// refusedText lists the problems that kept a save from writing.
func (m Model) refusedText() string {
	s, st := m.settings, m.style
	lines := []string{st.kind(collector.KindBlocker).Render("Not saved: " + plural(len(s.problems), "problem", "problems"))}
	for i, p := range s.problems {
		if i == 4 {
			lines = append(lines, st.dim.Render(fmt.Sprintf("… and %d more", len(s.problems)-i)))
			break
		}
		key := p.Key
		if key == "" {
			key = "file"
		}
		lines = append(lines, key+": "+p.Message)
	}
	return strings.Join(append(lines, st.dim.Render("The file on disk is unchanged. Fix it here; n goes to each problem.")), "\n")
}

// savedText says where the save went and offers devtrack install when a
// saved key needs it.
func (m Model) savedText() string {
	s, st := m.settings, m.style
	lines := []string{st.accent.Render(s.note), "Written to " + s.path + ". Comments and the rest of the file are unchanged."}
	if len(s.install) > 0 {
		lines = append(lines, strings.Join(s.install, ", ")+" changed: it takes effect after devtrack install runs again.",
			st.dim.Render("y run it now · n later"))
	}
	return strings.Join(lines, "\n")
}

// settingsStatus is the last outcome or the unsaved changes on the left
// and whether the edited text is valid on the right.
func (m Model) settingsStatus() string {
	s, st := m.settings, m.style
	left := s.note
	switch {
	case strings.HasPrefix(left, errPrefix):
		left = st.kind(collector.KindBlocker).Render(left)
	case left == "" && s.dirty():
		left = st.accent.Render("● " + plural(s.unsaved(), "unsaved change", "unsaved changes"))
	}
	right := st.dim.Render("✓ valid")
	if n := len(s.problems); n > 0 {
		right = st.kind(collector.KindBlocker).Render("✗ " + plural(n, "problem", "problems"))
	}
	return m.spread(left, right)
}

// hints are the keys of what is open in Settings.
func (s *settings) hints() [][][2]string {
	switch s.dialog {
	case addDialog:
		return [][][2]string{{{"←→", "kind"}, {"enter", "add"}, {"esc", "cancel"}}}
	case leaveDialog:
		return [][][2]string{{{"s", "save and leave"}, {"d", "discard"}, {"esc", "stay"}}}
	case overwriteDialog:
		return [][][2]string{{{"y", "overwrite"}, {"any other key", "keep the file"}}}
	case savedDialog:
		if len(s.install) > 0 {
			return [][][2]string{{{"y", "run devtrack install"}, {"n", "later"}}}
		}
	}
	if e := s.edit; e != nil {
		return e.hints()
	}
	keys := [][][2]string{{{"↑↓", "key"}, {"tab", "section"}}, {{"enter", "edit"}, {"space", "toggle"}, {"x", "reset to default"}}}
	if len(s.problems) > 0 {
		keys[1] = append(keys[1], [2]string{"n", "next problem"})
	}
	if l := s.list(); l != nil && !l.Single {
		keys = append(keys, [][2]string{{"a", "add " + l.Noun}, {"D", "remove"}})
	} else if l != nil && s.onSelector() {
		keys = append(keys, [][2]string{{"D", "remove"}})
	}
	return append(keys, [][2]string{{"ctrl+s", "save"}, {"esc", "back"}})
}

// hints are the keys of the editor.
func (e *fieldEdit) hints() [][][2]string {
	switch {
	case e.typing && e.field.Type == config.TypeSecret:
		return [][][2]string{{{"enter", "set"}, {"esc", "keep current"}}}
	case e.typing:
		return [][][2]string{{{"enter", "set"}, {"esc", "cancel"}}}
	case e.picks != nil:
		return [][][2]string{{{"←→", "choice"}, {"space", "pick"}, {"enter", "set"}, {"esc", "cancel"}}}
	case e.field.Type == config.TypeMap:
		return [][][2]string{{{"↑↓", "line"}, {"enter", "edit"}, {"a", "add"}, {"d", "remove"}}, {{"esc", "done"}}}
	}
	return [][][2]string{{{"↑↓", "line"}, {"enter", "edit"}, {"a", "add"}, {"d", "remove"}, {"K J", "move"}}, {{"esc", "done"}}}
}
