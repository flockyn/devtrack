package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/flockyn/devtrack/internal/config"
)

// settings is the Settings screen: the config file's sections and keys,
// changed in a copy of its text that ctrl+s saves.
type settings struct {
	path        string      // the file, as shown
	was, doc    *config.Doc // as read or last saved, and with the changes
	groups      []config.Group
	group       int    // the selected section
	row         int    // the selected row of the keys pane
	entry       string // the open entry of a list, such as "hosts[0]"
	top         int    // the first line of the keys pane that shows
	sectionsTop int    // the first line of the sections pane that shows
	problems    []config.Problem
	changes     []change
	edit        *fieldEdit
	dialog      dialog
	pick        int      // the kind the add dialog points at
	asking      []string // the required keys of a new entry still to ask for
	leaving     bool     // leave once the save or its dialog is done
	saving      bool     // a save runs
	install     []string // the keys of the last save that need devtrack install
	output      string   // the output of devtrack install
	note        string
	next        int // the problem n goes to next
	env         func(string) (string, bool)
}

// dialog is what the box under the panes asks or tells, if anything.
type dialog int

const (
	noDialog        dialog = iota
	refusedDialog          // the save was refused: the problems
	leaveDialog            // leave with unsaved changes?
	overwriteDialog        // the file changed on disk: overwrite it?
	savedDialog            // saved; offers devtrack install when it is needed
	addDialog              // the kind of a new entry
	installDialog          // the output of devtrack install
)

// change is a key whose value differs from the file's, both shown safely.
type change struct{ path, before, after string }

// configMsg is the config file read for Settings.
type configMsg struct {
	path string
	data []byte
	err  error
}

// configSavedMsg is the outcome of a save of data, and of reading the
// config again for the Today view after it.
type configSavedMsg struct {
	data      []byte
	err       error
	reloadErr error
}

// installedMsg is the outcome of devtrack install.
type installedMsg struct {
	out string
	err error
}

// OnlySettings returns m opened straight on Settings, which quits once left.
func (m Model) OnlySettings() Model {
	m.settingsOnly = true
	return m
}

// openSettings reads the config file for Settings.
func (m Model) openSettings() (tea.Model, tea.Cmd) {
	read := m.deps.Config
	m.note = ""
	return m, func() tea.Msg {
		path, data, err := read()
		return configMsg{path: path, data: data, err: err}
	}
}

// onConfig opens Settings on the file msg read, or notes why it cannot.
func (m Model) onConfig(msg configMsg) (tea.Model, tea.Cmd) {
	doc, err := config.ParseDoc(msg.data)
	if err == nil {
		err = msg.err
	}
	if err != nil {
		if m.settingsOnly {
			m.fatal = err
			return m, tea.Quit
		}
		m.note = errNote(err)
		return m, nil
	}
	lookup := m.deps.LookupEnv
	if lookup == nil {
		lookup = func(string) (string, bool) { return "", false }
	}
	s := &settings{path: msg.path, was: doc, groups: config.Groups(), env: lookup}
	s.setDoc(doc)
	m.settings = s
	return m, nil
}

// Err returns why the model quit without running, such as a config file
// Settings could not read.
func (m Model) Err() error { return m.fatal }

// setDoc makes doc the edited text and checks it again.
func (s *settings) setDoc(doc *config.Doc) {
	s.doc = doc
	s.problems = problemsOf(doc.Bytes())
	s.changes = s.diff()
	if s.dialog == refusedDialog && len(s.problems) == 0 {
		s.dialog = noDialog
	}
}

// apply sets the edited text to doc, or notes why the change failed.
func (s *settings) apply(doc *config.Doc, err error) {
	if err != nil {
		s.note = errNote(err)
		return
	}
	s.note = ""
	s.setDoc(doc)
}

// problemsOf checks data as config validate does.
func problemsOf(data []byte) []config.Problem {
	_, err := config.Parse("config", data)
	var ve *config.ValidationError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ve):
		return ve.Problems
	}
	return []config.Problem{{Message: err.Error()}}
}

// dirty reports whether the edited text differs from the file's.
func (s *settings) dirty() bool { return !bytes.Equal(s.was.Bytes(), s.doc.Bytes()) }

// unsaved is the number of changes to show, at least 1 when dirty.
func (s *settings) unsaved() int {
	if n := len(s.changes); n > 0 || !s.dirty() {
		return n
	}
	return 1
}

// item is one row of the keys pane: a key, an entry of a list, or the row
// that adds an entry.
type item struct {
	field config.Field // its Path is the whole key path
	label string
	entry string // an entry row's path
	add   bool
}

// list is the selected section's list, or nil.
func (s *settings) list() *config.List { return s.groups[s.group].List }

// items are the rows of the keys pane: the open entry's keys, or the
// section's keys and then its list's entries.
func (s *settings) items() []item {
	if s.entry != "" {
		return s.entryItems(s.list(), s.entry)
	}
	g := s.groups[s.group]
	var out []item
	for _, f := range g.Fields {
		out = append(out, item{field: f, label: label(f.Path)})
	}
	l := g.List
	switch {
	case l == nil:
	case l.Single:
		out = append(out, s.entryItems(l, l.Table)...)
	default:
		for i := range s.doc.Entries(l.Table) {
			p := fmt.Sprintf("%s[%d]", l.Table, i)
			out = append(out, item{entry: p, label: entryName(s.doc, l, p)})
		}
		out = append(out, item{add: true, label: "+ add " + l.Noun})
	}
	return out
}

// label is a key's path without its section's table.
func label(path string) string {
	if _, rest, ok := strings.Cut(path, "."); ok {
		return rest
	}
	return path
}

// entryName is what the entry at path of l in d is called: its plugin, or
// the list's noun.
func entryName(d *config.Doc, l *config.List, path string) string {
	if l.Kind == "" {
		return l.Noun
	}
	if v, _ := d.Value(path + "." + l.Kind.Selector()); v != nil {
		return fmt.Sprint(v)
	}
	return "?"
}

// entryItems are the keys of the entry at path: its plugin's, or the
// list's fixed ones, then any other key it has.
func (s *settings) entryItems(l *config.List, path string) []item {
	fields := l.Fields
	if l.Kind != "" {
		fields = config.EntryFields(l.Kind, s.text(path+"."+l.Kind.Selector()))
		if l.Kind == config.KindLLM {
			sel := config.Field{Path: l.Kind.Selector(), Type: config.TypeChoice, Choices: config.Names(l.Kind),
				About: "The model's API; changing it keeps the keys the new one shares."}
			fields = append([]config.Field{sel}, fields...)
		}
	}
	var out []item
	known := map[string]bool{l.Kind.Selector(): true}
	for _, f := range fields {
		rel := f.Path
		known[rel] = true
		f.Path = path + "." + rel
		out = append(out, item{field: f, label: rel})
	}
	v, _ := s.doc.Value(path)
	keys, _ := v.(map[string]any)
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if !known[k] {
			f := config.Field{Path: path + "." + k, Type: config.TypeSecret, About: "Not a key of this entry; x removes it."}
			out = append(out, item{field: f, label: k})
		}
	}
	return out
}

// text is the string at path, or "".
func (s *settings) text(path string) string {
	v, _ := s.doc.Value(path)
	str, _ := v.(string)
	return str
}

// selected is the selected row, clamped to the rows there are.
func (s *settings) selected() (item, bool) {
	items := s.items()
	if len(items) == 0 {
		return item{}, false
	}
	s.row = max(0, min(s.row, len(items)-1))
	return items[s.row], true
}

// onKey handles a key while no editor or dialog is open. It returns
// whether to leave Settings.
func (s *settings) onKey(msg tea.KeyMsg, deps Deps) (tea.Cmd, bool) {
	s.output = ""
	s.dialog = noDialog // what is left open here only tells
	switch msg.String() {
	case "up", "k":
		s.row = max(0, s.row-1)
	case "down", "j":
		s.row++
		s.selected()
	case "tab", "shift+tab":
		s.moveGroup(msg.String() == "tab")
	case "enter":
		return s.onEnter(), false
	case " ":
		s.toggle()
	case "x":
		s.reset()
	case "n":
		s.nextProblem()
	case "a":
		s.openAdd()
	case "D":
		s.remove()
	case "ctrl+s":
		return s.save(deps, false), false
	case "esc", "q":
		if s.entry != "" {
			s.closeEntry()
			return nil, false
		}
		return nil, s.requestLeave()
	}
	return nil, false
}

// requestLeave reports whether to leave at once, or asks to save, discard
// or stay when there are unsaved changes.
func (s *settings) requestLeave() bool {
	if s.dirty() {
		s.dialog = leaveDialog
		return false
	}
	return true
}

// moveGroup selects the next or previous section, wrapping around.
func (s *settings) moveGroup(forward bool) {
	step := len(s.groups) - 1
	if forward {
		step = 1
	}
	s.group, s.row, s.entry, s.top = (s.group+step)%len(s.groups), 0, "", 0
}

// closeEntry goes back from the open entry to its list, on its row.
func (s *settings) closeEntry() {
	path := s.entry
	s.entry, s.asking = "", nil
	for i, it := range s.items() {
		if it.entry == path {
			s.row = i
		}
	}
}

// onEnter edits the selected key, opens the selected entry or adds one.
func (s *settings) onEnter() tea.Cmd {
	it, ok := s.selected()
	switch {
	case !ok:
	case it.add:
		s.openAdd()
	case it.entry != "":
		s.entry, s.row, s.top = it.entry, 0, 0
	default:
		return s.startEdit(it.field)
	}
	return nil
}

// toggle flips the selected on/off key or moves its choice to the next one.
func (s *settings) toggle() {
	it, ok := s.selected()
	if !ok || it.entry != "" || it.add {
		return
	}
	f := it.field
	switch f.Type {
	case config.TypeBool:
		on, _ := s.current(f).(bool)
		s.apply(s.doc.Set(f.Path, !on))
	case config.TypeChoice:
		cur, _ := s.current(f).(string)
		next := f.Choices[(slices.Index(f.Choices, cur)+1)%len(f.Choices)]
		s.apply(s.doc.Set(f.Path, next))
	}
}

// current is f's value, or its default when it is unset.
func (s *settings) current(f config.Field) any {
	if v, ok := s.doc.Value(f.Path); ok {
		return v
	}
	return f.Default
}

// reset removes the selected key from the file, so its default applies.
func (s *settings) reset() {
	if it, ok := s.selected(); ok && it.entry == "" && !it.add {
		s.apply(s.doc.Delete(it.field.Path))
	}
}

// remove removes the selected or open entry, or the LLM.
func (s *settings) remove() {
	it, _ := s.selected()
	path := it.entry
	switch l := s.list(); {
	case s.entry != "":
		path = s.entry
	case l != nil && l.Single && !s.onSelector():
		s.note = "D on the provider row removes the LLM."
		return
	case l != nil && l.Single:
		path = l.Table
	}
	if path == "" {
		return
	}
	s.apply(s.doc.Delete(path))
	s.entry, s.asking = "", nil
}

// onSelector reports whether the selected row is the kind of a single
// table's plugin, such as the LLM's provider.
func (s *settings) onSelector() bool {
	it, ok := s.selected()
	l := s.list()
	return ok && l != nil && it.field.Path == l.Table+"."+l.Kind.Selector()
}

// openAdd asks for the kind of a new entry, or adds one to a list of
// fixed keys at once.
func (s *settings) openAdd() {
	l := s.list()
	if l == nil || l.Single || s.entry != "" {
		return
	}
	if l.Kind == "" {
		s.addEntry("")
		return
	}
	s.dialog, s.pick = addDialog, 0
}

// onAddKey handles a key in the dialog that picks a new entry's kind.
func (s *settings) onAddKey(msg tea.KeyMsg) tea.Cmd {
	names := config.Names(s.list().Kind)
	switch msg.String() {
	case "left", "h", "up", "k":
		s.pick = (s.pick + len(names) - 1) % len(names)
	case "right", "l", "down", "j", "tab":
		s.pick = (s.pick + 1) % len(names)
	case "enter":
		s.dialog = noDialog
		return s.addEntry(names[s.pick])
	case "esc":
		s.dialog = noDialog
	}
	return nil
}

// addEntry adds an entry of kind name to the section's list, opens it and
// asks for its required keys.
func (s *settings) addEntry(name string) tea.Cmd {
	l := s.list()
	doc, path, err := s.doc.AppendEntry(l.Table)
	if err == nil && name != "" {
		doc, err = doc.Set(path+"."+l.Kind.Selector(), name)
	}
	if err != nil {
		s.note = errNote(err)
		return nil
	}
	s.apply(doc, nil)
	s.entry, s.row, s.top = path, 0, 0
	s.asking = nil
	for _, it := range s.items() {
		f := it.field
		switch {
		case !f.Required:
		case f.Type == config.TypeChoice:
			s.apply(s.doc.Set(f.Path, f.Choices[0]))
		default:
			s.asking = append(s.asking, f.Path)
		}
	}
	return s.askNext()
}

// askNext opens the editor of the next required key of a new entry.
func (s *settings) askNext() tea.Cmd {
	if len(s.asking) == 0 {
		return nil
	}
	path := s.asking[0]
	s.asking = s.asking[1:]
	for i, it := range s.items() {
		if it.field.Path == path {
			s.row = i
			return s.startEdit(it.field)
		}
	}
	return nil
}

// nextProblem selects the key of the next problem, in the order of the file.
func (s *settings) nextProblem() {
	for range s.problems {
		p := s.problems[s.next%len(s.problems)]
		s.next++
		if s.locate(p.Key) {
			return
		}
	}
}

// locate selects the row of the key path, opening its section and entry;
// with no such row, the selection stays.
func (s *settings) locate(path string) bool {
	group, entry, row, top := s.group, s.entry, s.row, s.top
	for gi, g := range s.groups {
		s.group, s.entry, s.top = gi, "", 0
		if l := g.List; l != nil && !l.Single && strings.HasPrefix(path, l.Table+"[") {
			end := len(l.Table) + strings.IndexByte(path[len(l.Table):], ']') + 1
			s.entry = path[:end]
		}
		for i, it := range s.items() {
			if covers(it.field.Path, path) || it.entry != "" && covers(it.entry, path) {
				s.row = i
				return true
			}
		}
	}
	s.group, s.entry, s.row, s.top = group, entry, row, top
	return false
}

// covers reports whether a problem with key is about the key path.
func covers(path, key string) bool {
	return path != "" && (key == path || strings.HasPrefix(key, path+".") || strings.HasPrefix(key, path+"["))
}

// problemsAt returns the problems about path.
func (s *settings) problemsAt(path string) []config.Problem {
	var out []config.Problem
	for _, p := range s.problems {
		if covers(path, p.Key) {
			out = append(out, p)
		}
	}
	return out
}

// changedAt reports whether path or a key under it changed.
func (s *settings) changedAt(path string) (change, bool) {
	for _, c := range s.changes {
		if covers(path, c.path) {
			return c, true
		}
	}
	return change{}, false
}

// save writes the edited text over the file, refusing it while it has
// problems; force overwrites a file that changed on disk.
func (s *settings) save(deps Deps, force bool) tea.Cmd {
	if s.saving {
		return nil
	}
	if !s.dirty() {
		s.note = "Nothing to save."
		return nil
	}
	if len(s.problems) > 0 {
		s.dialog, s.leaving = refusedDialog, false
		return nil
	}
	s.dialog, s.note, s.saving = noDialog, "Saving…", true
	was, data, write, reload := s.was.Bytes(), s.doc.Bytes(), deps.SaveConfig, deps.Reload
	return func() tea.Msg {
		msg := configSavedMsg{data: data, err: write(was, data, force)}
		if msg.err == nil && reload != nil {
			msg.reloadErr = reload()
		}
		return msg
	}
}

// saveTyped sets the typed value, as enter does, then saves, unless the
// typed text cannot be set.
func (s *settings) saveTyped(deps Deps) tea.Cmd {
	if !s.commitTyped() {
		s.edit.problems = s.typedProblems()
		return nil
	}
	s.edit, s.asking = nil, nil
	return s.save(deps, false)
}

// onSaved takes the outcome of a save. It returns whether to leave Settings.
func (s *settings) onSaved(msg configSavedMsg) bool {
	s.note, s.saving = "", false
	switch {
	case errors.Is(msg.err, config.ErrChanged):
		s.dialog = overwriteDialog
		return false
	case msg.err != nil:
		s.note, s.leaving = errNote(msg.err), false
		return false
	}
	saved, err := config.ParseDoc(msg.data)
	if err != nil {
		s.note = errNote(err)
		return false
	}
	s.install = s.needInstall(saved)
	s.note = fmt.Sprintf("✓ Saved %s", plural(s.unsaved(), "change", "changes"))
	if msg.reloadErr != nil {
		s.note = "✓ Saved, but Today could not read it again: " + msg.reloadErr.Error()
	}
	s.was = saved
	s.setDoc(s.doc)
	s.dialog = savedDialog
	return s.leaving && len(s.install) == 0
}

// needInstall returns the keys that take effect only after devtrack install
// and differ between the file's text and saved.
func (s *settings) needInstall(saved *config.Doc) []string {
	var keys []string
	for _, g := range s.groups {
		for _, f := range g.Fields {
			before, _ := s.was.Value(f.Path)
			after, _ := saved.Value(f.Path)
			if f.Install && !reflect.DeepEqual(before, after) {
				keys = append(keys, f.Path)
			}
		}
	}
	before, after := parsed(s.was), parsed(saved)
	if after.WantsBot() && !before.WantsBot() { // install starts the bot, but never stops it
		if before.Pipeline.Mode != after.Pipeline.Mode {
			keys = append(keys, "pipeline.mode")
		}
		if (before.Output("telegram") == nil) != (after.Output("telegram") == nil) {
			keys = append(keys, "outputs")
		}
	}
	return keys
}

// parsed is d's config, or the default one when d does not pass validation.
func parsed(d *config.Doc) *config.Config {
	if cfg, err := config.Parse("config", d.Bytes()); err == nil {
		return cfg
	}
	cfg := config.Default()
	return &cfg
}

// onDialogKey handles a key in the open dialog. It returns whether to
// leave Settings.
func (s *settings) onDialogKey(ctx context.Context, msg tea.KeyMsg, deps Deps) (tea.Cmd, bool) {
	k := msg.String()
	switch s.dialog {
	case addDialog:
		return s.onAddKey(msg), false
	case leaveDialog:
		switch k {
		case "s":
			s.leaving = true
			return s.save(deps, false), false
		case "d":
			return nil, true
		case "esc":
			s.dialog = noDialog
		}
	case overwriteDialog:
		s.dialog = noDialog
		if k == "y" {
			return s.save(deps, true), false
		}
		s.note, s.leaving = "Not saved: the file on disk is unchanged.", false
	case savedDialog:
		if k == "y" {
			s.note, s.dialog = "Running devtrack install…", noDialog
			return func() tea.Msg { out, err := deps.Install(ctx); return installedMsg{out: out, err: err} }, false
		}
		s.dialog, s.install = noDialog, nil
		return nil, s.leaving
	}
	return nil, false
}

// onInstalled shows the output of devtrack install. It returns whether to
// leave Settings.
func (s *settings) onInstalled(msg installedMsg) bool {
	s.install, s.output, s.note = nil, msg.out, "✓ Ran devtrack install"
	if msg.err != nil {
		s.note = errNote(msg.err)
	}
	s.dialog = installDialog
	return false
}

// diff lists the keys of every section whose values differ between the
// file's text and the edited one.
func (s *settings) diff() []change {
	var out []change
	for _, g := range s.groups {
		for _, f := range g.Fields {
			if c, ok := s.diffKey(f, f.Path); ok {
				out = append(out, c)
			}
		}
		if g.List != nil {
			out = append(out, s.diffList(g.List)...)
		}
	}
	return out
}

// diffKey is the change of f at path, if it changed.
func (s *settings) diffKey(f config.Field, path string) (change, bool) {
	before, inWas := s.was.Value(path)
	after, inDoc := s.doc.Value(path)
	if inWas == inDoc && reflect.DeepEqual(before, after) {
		return change{}, false
	}
	return change{path: path, before: plainValue(f, before, inWas), after: plainValue(f, after, inDoc)}, true
}

// diffList is the changes of a list's entries: added, removed, or by key.
func (s *settings) diffList(l *config.List) []change {
	var out []change
	if l.Single {
		return s.diffEntry(l, l.Table)
	}
	was, now := s.was.Entries(l.Table), s.doc.Entries(l.Table)
	for i := range max(was, now) {
		p := fmt.Sprintf("%s[%d]", l.Table, i)
		switch {
		case i >= was:
			out = append(out, change{path: p, before: "none", after: "added " + entryName(s.doc, l, p)})
		case i >= now:
			out = append(out, change{path: p, before: entryName(s.was, l, p), after: "removed"})
		default:
			out = append(out, s.diffEntry(l, p)...)
		}
	}
	return out
}

// diffEntry is the changes of the keys of the entry at path.
func (s *settings) diffEntry(l *config.List, path string) []change {
	keys := map[string]any{}
	for _, d := range []*config.Doc{s.was, s.doc} {
		v, _ := d.Value(path)
		m, _ := v.(map[string]any)
		maps.Copy(keys, m)
	}
	types := map[string]config.Field{}
	for _, it := range s.entryItems(l, path) {
		types[strings.TrimPrefix(it.field.Path, path+".")] = it.field
	}
	var out []change
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		f, ok := types[k]
		if !ok {
			f = config.Field{Type: config.TypeSecret}
		}
		if l.Kind != "" && k == l.Kind.Selector() {
			f = config.Field{}
		}
		if c, ok := s.diffKey(f, path+"."+k); ok {
			out = append(out, c)
		}
	}
	return out
}

// asks reports whether the open dialog waits for an answer.
func (s *settings) asks() bool {
	switch s.dialog {
	case addDialog, leaveDialog, overwriteDialog:
		return true
	case savedDialog:
		return len(s.install) > 0
	}
	return false
}

// onSettingsKey passes a key to Settings' dialog, editor or rows.
func (m Model) onSettingsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.settings
	var cmd tea.Cmd
	leave := false
	switch {
	case s.dialog == installDialog && s.leaving:
		leave = true
	case s.asks():
		cmd, leave = s.onDialogKey(m.ctx, msg, m.deps)
	case s.edit != nil && s.edit.typing && msg.String() == "ctrl+s":
		cmd = s.saveTyped(m.deps)
	case s.edit != nil:
		cmd = s.onEditKey(msg)
	default:
		cmd, leave = s.onKey(msg, m.deps)
	}
	if leave {
		return m.leaveSettings()
	}
	return m, cmd
}

// onSettingsMsg takes the outcome of a save or of devtrack install.
func (m Model) onSettingsMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	s := m.settings
	if s == nil {
		return m, nil
	}
	leave := false
	switch msg := msg.(type) {
	case configSavedMsg:
		leave = s.onSaved(msg)
	case installedMsg:
		leave = s.onInstalled(msg)
	}
	if leave {
		return m.leaveSettings()
	}
	return m, nil
}

// leaveSettings goes back to the day's list, read again, or quits Settings alone.
func (m Model) leaveSettings() (tea.Model, tea.Cmd) {
	m.settings = nil
	if m.settingsOnly {
		return m, tea.Quit
	}
	return m, m.load()
}
