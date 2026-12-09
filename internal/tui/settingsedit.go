package tui

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/flockyn/devtrack/internal/config"
)

// fieldEdit is the editor open on one key: a text input, a list of lines,
// or a picker of choices.
type fieldEdit struct {
	field  config.Field
	input  textinput.Model
	lines  []string // a list's lines, or a table's as "key = value"
	line   int      // the selected line
	typing bool     // the input is open, on the key's text or on a line
	adding bool     // the input adds a line after the selected one
	picks  []bool   // which choices a TypeChoices key holds
	at     int      // the choice the picker points at
	err    string   // why the typed text cannot be set
	// problems are what config validate says of the typed value, checked
	// once per key rather than per frame.
	problems []string
}

// lined reports whether the key is edited as lines.
func (e *fieldEdit) lined() bool {
	return e.field.Type == config.TypeStrings || e.field.Type == config.TypeMap
}

// newInput returns an input holding value, its cursor at the end.
func newInput(value string) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.Cursor.SetMode(cursor.CursorStatic)
	in.SetValue(value)
	in.CursorEnd()
	return in
}

// startEdit opens the editor that suits f's type, or flips an on/off key
// or a choice at once.
func (s *settings) startEdit(f config.Field) tea.Cmd {
	e := &fieldEdit{field: f}
	switch f.Type {
	case config.TypeBool, config.TypeChoice:
		s.toggle()
		return s.askNext()
	case config.TypeChoices:
		cur := asStrings(s.current(f))
		e.picks = make([]bool, len(f.Choices))
		for i, c := range f.Choices {
			e.picks[i] = slices.Contains(cur, c)
		}
	case config.TypeStrings:
		e.lines = asStrings(s.current(f))
	case config.TypeMap:
		e.lines = mapLines(s.current(f))
	default:
		e.typing, e.input = true, newInput(s.editText(f))
		if f.Type == config.TypeSecret {
			e.input.Placeholder = "a new value, or env:NAME"
			e.echo()
		}
	}
	s.edit = e
	if e.typing {
		e.problems = s.typedProblems()
		return e.input.Focus()
	}
	return nil
}

// editText is the text an input starts with: the value, or its default,
// but nothing for a secret or a URL with a password, which never show.
func (s *settings) editText(f config.Field) string {
	v := s.current(f)
	str, isText := v.(string)
	switch {
	case f.Type == config.TypeSecret:
		return ""
	case isText && config.MaskValue(config.TypeString, str) != str:
		return ""
	case v == nil:
		return ""
	}
	return fmt.Sprint(v)
}

// echo hides a typed secret unless it is an env:NAME reference.
func (e *fieldEdit) echo() {
	if e.field.Type != config.TypeSecret {
		return
	}
	e.input.EchoMode = textinput.EchoPassword
	if _, ref := config.Secret(e.input.Value()).EnvName(); ref {
		e.input.EchoMode = textinput.EchoNormal
	}
}

// maskPassword is text with what config.MaskValue hides of a URL starred
// one for one: the password, as in https://user:password@host, or the user
// of an http or https URL without one, often a token.
func maskPassword(text string) string {
	scheme, rest, ok := strings.Cut(text, "://")
	if !ok {
		return text
	}
	start := len(text) - len(rest)
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	at := strings.LastIndexByte(rest, '@')
	colon := strings.IndexByte(rest, ':')
	web := scheme == "https" || scheme == "http"
	if at < 0 || (colon < 0 || colon > at) && !web {
		return text
	}
	from, to := start+colon+1, start+at
	if colon < 0 || colon > at {
		from = start
	}
	return text[:from] + strings.Repeat("*", utf8.RuneCountInString(text[from:to])) + text[to:]
}

// asStrings returns the strings of a decoded list.
func asStrings(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, fmt.Sprint(item))
	}
	return out
}

// mapLines returns a decoded table of strings as "key = value" lines.
func mapLines(v any) []string {
	m, _ := v.(map[string]any)
	var out []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		path := k
		if strings.Contains(k, "=") || strings.HasPrefix(k, `"`) {
			path = strconv.Quote(k)
		}
		out = append(out, fmt.Sprintf("%s = %v", path, m[k]))
	}
	return out
}

// onEditKey handles a key in the open editor, then checks what is typed.
func (s *settings) onEditKey(msg tea.KeyMsg) tea.Cmd {
	var cmd tea.Cmd
	switch e := s.edit; {
	case e.typing:
		cmd = s.onTypingKey(msg)
	case e.picks != nil:
		s.onPickKey(msg)
	default:
		cmd = s.onLinesKey(msg)
	}
	if s.edit != nil {
		s.edit.problems = s.typedProblems()
	}
	return cmd
}

// onTypingKey handles a key in the input.
func (s *settings) onTypingKey(msg tea.KeyMsg) tea.Cmd {
	e := s.edit
	switch msg.Type {
	case tea.KeyEsc:
		if e.lined() {
			e.typing, e.adding, e.err = false, false, ""
			return nil
		}
		s.edit, s.asking = nil, nil
		return nil
	case tea.KeyEnter:
		if !s.commitTyped() || s.edit != nil {
			return nil
		}
		return s.askNext()
	}
	var cmd tea.Cmd
	e.input, cmd = e.input.Update(msg)
	e.err = ""
	e.echo()
	return cmd
}

// commitTyped sets the typed value, closing the input, or a single key's
// editor; false when the text cannot be set.
func (s *settings) commitTyped() bool {
	e := s.edit
	v, err := e.candidate()
	if err != nil {
		e.err = err.Error()
		return false
	}
	if e.lined() {
		e.commitLine()
		s.apply(s.doc.Set(e.field.Path, v))
		return true
	}
	if v != nil {
		s.apply(s.doc.Set(e.field.Path, v))
	}
	s.edit = nil
	return true
}

// candidate is the value the editor would set: the typed one, or the lines
// with the typed line in place. A secret left empty is nil, kept as it is.
func (e *fieldEdit) candidate() (any, error) {
	text := e.input.Value()
	if !e.lined() {
		return typedValue(e.field, text)
	}
	lines := e.lines
	if e.typing {
		lines, _ = e.withTyped()
	}
	lines = slices.DeleteFunc(slices.Clone(lines), blank)
	if e.field.Type == config.TypeStrings {
		return lines, nil
	}
	m := map[string]string{}
	for _, l := range lines {
		k, v, ok := splitPathName(l)
		if !ok {
			return nil, fmt.Errorf("write %q as path = name", l)
		}
		m[k] = v
	}
	return m, nil
}

func blank(line string) bool { return strings.TrimSpace(line) == "" }

// splitPathName splits a "path = name" line at its last =, or after its
// path when that is quoted, as "a = b" = name.
func splitPathName(line string) (path, name string, ok bool) {
	line = strings.TrimSpace(line)
	if q, err := strconv.QuotedPrefix(line); err == nil {
		path, _ = strconv.Unquote(q)
		name, ok = strings.CutPrefix(strings.TrimSpace(line[len(q):]), "=")
		return path, strings.TrimSpace(name), ok && path != ""
	}
	i := strings.LastIndexByte(line, '=')
	if i < 0 || strings.TrimSpace(line[:i]) == "" {
		return "", "", false
	}
	return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:]), true
}

// typedValue is text as a value of f's type.
func typedValue(f config.Field, text string) (any, error) {
	switch f.Type {
	case config.TypeInt:
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return nil, errors.New("want a whole number")
		}
		return n, nil
	case config.TypeSecret:
		if text == "" {
			return nil, nil
		}
	}
	return text, nil
}

// withTyped is a copy of the lines with the typed one added after the
// selected line or in its place, and the typed line's index.
func (e *fieldEdit) withTyped() ([]string, int) {
	lines, at := slices.Clone(e.lines), e.line
	if e.adding {
		at = min(e.line+1, len(lines))
		return slices.Insert(lines, at, e.input.Value()), at
	}
	lines[at] = e.input.Value()
	return lines, at
}

// commitLine puts the typed line in the lines and closes the input.
func (e *fieldEdit) commitLine() {
	e.lines, e.line = e.withTyped()
	if blank(e.lines[e.line]) {
		e.lines = slices.Delete(e.lines, e.line, e.line+1)
		e.line = max(0, min(e.line, len(e.lines)-1))
	}
	e.typing, e.adding = false, false
}

// onLinesKey handles a key in the editor of a list or table.
func (s *settings) onLinesKey(msg tea.KeyMsg) tea.Cmd {
	e := s.edit
	switch msg.String() {
	case "up", "k":
		e.line = max(0, e.line-1)
	case "down", "j":
		e.line = max(0, min(e.line+1, len(e.lines)-1))
	case "enter":
		if len(e.lines) == 0 {
			return e.open("", true)
		}
		return e.open(e.lines[e.line], false)
	case "a":
		return e.open("", true)
	case "d", "delete", "backspace":
		if len(e.lines) > 0 {
			e.lines = slices.Delete(e.lines, e.line, e.line+1)
			e.line = max(0, min(e.line, len(e.lines)-1))
			s.applyLines()
		}
	case "K", "shift+up", "J", "shift+down":
		s.moveLine(msg.String() == "K" || msg.String() == "shift+up")
	case "esc":
		s.edit = nil
	}
	return nil
}

// open opens the input on a line, or on a new one when adding.
func (e *fieldEdit) open(text string, adding bool) tea.Cmd {
	e.typing, e.adding, e.err, e.input = true, adding, "", newInput(text)
	return e.input.Focus()
}

// moveLine moves the selected line of a list up or down.
func (s *settings) moveLine(up bool) {
	e := s.edit
	to := e.line + 1
	if up {
		to = e.line - 1
	}
	if e.field.Type != config.TypeStrings || to < 0 || to >= len(e.lines) {
		return
	}
	e.lines[e.line], e.lines[to] = e.lines[to], e.lines[e.line]
	e.line = to
	s.applyLines()
}

// applyLines sets the key to the editor's lines.
func (s *settings) applyLines() {
	v, err := s.edit.candidate()
	if err != nil {
		s.edit.err = err.Error()
		return
	}
	s.apply(s.doc.Set(s.edit.field.Path, v))
}

// onPickKey handles a key in the picker of choices.
func (s *settings) onPickKey(msg tea.KeyMsg) {
	e := s.edit
	n := len(e.picks)
	switch msg.String() {
	case "left", "h":
		e.at = (e.at + n - 1) % n
	case "right", "l", "tab":
		e.at = (e.at + 1) % n
	case " ":
		e.picks[e.at] = !e.picks[e.at]
	case "enter":
		var picked []string
		for i, on := range e.picks {
			if on {
				picked = append(picked, e.field.Choices[i])
			}
		}
		s.apply(s.doc.Set(e.field.Path, picked))
		s.edit = nil
	case "esc":
		s.edit = nil
	}
}

// typedProblems are what config validate would say of the typed value.
func (s *settings) typedProblems() []string {
	e := s.edit
	if e == nil || !e.typing {
		return nil
	}
	if e.err != "" {
		return []string{e.err}
	}
	v, err := e.candidate()
	if err != nil {
		return []string{err.Error()}
	}
	if v == nil {
		return nil
	}
	doc, err := s.doc.Set(e.field.Path, v)
	if err != nil {
		return []string{err.Error()}
	}
	var out []string
	for _, p := range problemsOf(doc.Bytes()) {
		if covers(e.field.Path, p.Key) {
			out = append(out, p.Message)
		}
	}
	return out
}

// envNote says whether the variable an env:NAME secret names is set, or
// "" for a value that is no reference.
func (s *settings) envNote(text string) (note string, set bool) {
	name, ok := config.Secret(text).EnvName()
	if !ok || name == "" {
		return "", false
	}
	if v, found := s.env(name); found && v != "" {
		return name + " is set in this shell", true
	}
	return name + " is not set in this shell", false
}

// plainValue is v, a value of f, as the unsaved-changes list shows it,
// secrets masked.
func plainValue(f config.Field, v any, set bool) string {
	if !set {
		return "not set"
	}
	switch v := v.(type) {
	case string:
		return config.MaskValue(f.Type, v)
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = plainValue(f, item, true)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		parts := make([]string, 0, len(v))
		for _, k := range slices.Sorted(maps.Keys(v)) {
			parts = append(parts, k+" = "+plainValue(f, v[k], true))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}
