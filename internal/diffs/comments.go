package diffs

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// syntax is how a language writes comments.
type syntax struct {
	line      []string    // line comment markers
	blocks    [][2]string // block comment markers, open and close
	docstring bool        // blocks are strings, and comments only where a statement starts
	quotes    string      // string quote characters, inside which nothing is a comment
	attribute bool        // "#[" starts an attribute, not a comment
}

var (
	cLike  = syntax{line: []string{"//"}, blocks: [][2]string{{"/*", "*/"}}, quotes: "\"'`"}
	css    = syntax{blocks: [][2]string{{"/*", "*/"}}, quotes: "\"'"}
	hash   = syntax{line: []string{"#"}, quotes: "\"'"}
	python = syntax{line: []string{"#"}, blocks: [][2]string{{`"""`, `"""`}, {`'''`, `'''`}}, docstring: true, quotes: "\"'"}
	dash   = syntax{line: []string{"--"}, blocks: [][2]string{{"/*", "*/"}}, quotes: "\"'"}
	markup = syntax{blocks: [][2]string{{"<!--", "-->"}}}
	lua    = syntax{line: []string{"--"}, blocks: [][2]string{{"--[[", "]]"}}, quotes: "\"'"}
	php    = syntax{line: []string{"//", "#"}, blocks: [][2]string{{"/*", "*/"}}, quotes: "\"'`", attribute: true}
	// component is a single-file component: markup with a script.
	component = syntax{line: []string{"//"}, blocks: [][2]string{{"<!--", "-->"}, {"/*", "*/"}}, quotes: "\"'`"}
)

// languages maps file extensions, and some file names, to their syntax.
var languages = func() map[string]syntax {
	m := map[string]syntax{}
	add := func(s syntax, names ...string) {
		for _, n := range names {
			m[n] = s
		}
	}
	add(cLike, ".go", ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".java", ".kt", ".kts", ".c", ".h", ".cc",
		".cpp", ".cxx", ".hpp", ".cs", ".swift", ".rs", ".scala", ".dart", ".groovy", ".gradle", ".scss",
		".less", ".proto")
	add(css, ".css")
	add(hash, ".rb", ".sh", ".bash", ".zsh", ".yaml", ".yml", ".toml", ".pl", ".r", ".ps1", ".tf", ".hcl", ".mk",
		".cmake", "dockerfile", "makefile")
	add(python, ".py", ".pyi")
	add(dash, ".sql", ".hs")
	add(lua, ".lua")
	add(php, ".php")
	add(markup, ".html", ".htm", ".xhtml", ".xml", ".svg")
	add(component, ".vue", ".svelte")
	return m
}()

// languageOf returns the syntax of the file at the slash path p, and whether
// its language is known.
func languageOf(p string) (syntax, bool) {
	name := strings.ToLower(path.Base(p))
	if s, ok := languages[path.Ext(name)]; ok {
		return s, true
	}
	s, ok := languages[name]
	return s, ok
}

// state is where a line starts: in a block or not, and for Python whether a
// statement can start there.
type state struct {
	close string // the open block's close marker, or ""
	str   bool   // the open block is a string, whose lines are code
	depth int    // brackets left open
	cont  bool   // the last code line goes on to the next
}

// stripped is a changed line once its comments are left out.
type stripped struct {
	code    string
	comment bool // the line held only comments, or may be inside one
}

// hunk is a hunk of a file: its header, where its sides start in the old and
// new file, and its changed lines.
type hunk struct {
	header           string
	oldStart, oldLen int
	newStart, newLen int
	lines            []string
}

// hunkRange matches a hunk header: where its sides start, and their lengths.
var hunkRange = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// stripComments returns hunks without comment-only lines, trailing comments
// or empty hunks, and how many lines it left out as comments. current is
// the new file's lines when known. Hunks of an unknown language stay as they are.
func stripComments(p string, hunks, current []string) ([]string, int) {
	s, ok := languageOf(p)
	if !ok {
		return hunks, 0
	}
	hs := parseHunks(hunks)
	var res [][]stripped
	if old, ok := oldFile(hs, current); ok {
		res = s.inFile(hs, old, current)
	} else {
		res = s.inHunks(hs)
	}
	var out []string
	comments := 0
	for i, h := range hs {
		kept := []string{h.header}
		for j, line := range h.lines {
			if r := res[i][j]; r.comment {
				comments++
			} else {
				kept = append(kept, line[:1]+r.code)
			}
		}
		if len(kept) > 1 {
			out = append(out, kept...)
		}
	}
	return out, comments
}

// parseHunks splits hunk lines into hunks.
func parseHunks(lines []string) []hunk {
	var hs []hunk
	for _, l := range lines {
		if !changed(l) {
			m := hunkRange.FindStringSubmatch(l)
			h := hunk{header: l}
			if m != nil {
				h.oldStart, h.oldLen = atoi(m[1]), count(m[2])
				h.newStart, h.newLen = atoi(m[3]), count(m[4])
			}
			hs = append(hs, h)
			continue
		}
		if len(hs) > 0 {
			hs[len(hs)-1].lines = append(hs[len(hs)-1].lines, l)
		}
	}
	return hs
}

// before returns how many lines of the new file come before h's side.
func (h hunk) before() int {
	if h.newLen > 0 {
		return h.newStart - 1
	}
	return h.newStart
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// oldFile returns the old file up to the last hunk, made from current by
// undoing the hunks, and whether current holds each hunk's added lines where
// the hunk says, so it is the new file.
func oldFile(hs []hunk, current []string) ([]string, bool) {
	if current == nil || len(hs) == 0 {
		return nil, false
	}
	var old []string
	from := 0
	for _, h := range hs {
		before := h.before()
		if before < from || before+h.newLen > len(current) {
			return nil, false
		}
		old = append(old, current[from:before]...)
		at := before
		for _, l := range h.lines {
			if l[0] == '-' {
				old = append(old, l[1:])
				continue
			}
			if strings.TrimSuffix(current[at], "\r") != l[1:] {
				return nil, false
			}
			at++
		}
		from = before + h.newLen
	}
	return old, true
}

// inFile strips each changed line in the old or new file, scanned from the
// start to the last hunk.
func (s syntax) inFile(hs []hunk, old, current []string) [][]stripped {
	last := hs[len(hs)-1]
	oldRes, newRes := s.scan(old), s.scan(current[:last.before()+last.newLen])
	res := make([][]stripped, len(hs))
	for i, h := range hs {
		o, n := h.oldStart-1, h.newStart-1
		for _, l := range h.lines {
			if l[0] == '-' {
				res[i] = append(res[i], at(oldRes, o))
				o++
			} else {
				res[i] = append(res[i], at(newRes, n))
				n++
			}
		}
	}
	return res
}

// at returns res[i], or a comment for a line out of range.
func at(res []stripped, i int) stripped {
	if i < 0 || i >= len(res) {
		return stripped{comment: true}
	}
	return res[i]
}

// scan strips each line of a whole file.
func (s syntax) scan(lines []string) []stripped {
	out := make([]stripped, len(lines))
	var st state
	for i, l := range lines {
		code, comment := s.strip(strings.TrimSuffix(l, "\r"), &st)
		out[i] = stripped{code, comment}
	}
	return out
}

// inHunks strips each side of each hunk on its own. A side starting past
// the file's first line may start inside a block comment: its lines count
// as comments until a block's end settles it.
func (s syntax) inHunks(hs []hunk) [][]stripped {
	res := make([][]stripped, len(hs))
	for i, h := range hs {
		var sts [2]state
		known := [2]bool{h.oldStart <= 1 || len(s.blocks) == 0, h.newStart <= 1 || len(s.blocks) == 0}
		for _, l := range h.lines {
			side := 0
			if l[0] == '+' {
				side = 1
			}
			if !known[side] {
				known[side] = s.closesBlock(l[1:])
				res[i] = append(res[i], stripped{comment: true})
				continue
			}
			code, comment := s.strip(l[1:], &sts[side])
			res[i] = append(res[i], stripped{code, comment})
		}
	}
	return res
}

// closesBlock reports whether line ends a block comment, so that the next
// line starts outside one. A block whose markers are the same never does.
func (s syntax) closesBlock(line string) bool {
	for _, b := range s.blocks {
		if b[0] != b[1] && strings.Contains(line, b[1]) {
			return true
		}
	}
	return false
}

// strip returns line without its comments, and whether the line held only
// comments. st is where the line starts, and is updated for the next line.
func (s syntax) strip(line string, st *state) (string, bool) {
	var code strings.Builder
	rest, comment := line, st.close != "" && !st.str
	for rest != "" {
		if st.close != "" {
			i := strings.Index(rest, st.close)
			switch {
			case st.str && i < 0:
				code.WriteString(rest)
			case st.str:
				code.WriteString(rest[:i+len(st.close)])
			default:
				comment = true
			}
			if i < 0 {
				break
			}
			rest, st.close, st.str = rest[i+len(st.close):], "", false
			continue
		}
		statement := rest == line && st.depth == 0 && !st.cont
		i, m := s.next(rest, statement)
		if i < 0 {
			s.track(rest, st)
			code.WriteString(rest)
			break
		}
		s.track(rest[:i], st)
		if m.str {
			code.WriteString(rest[:i+len(m.open)])
			rest, st.close, st.str = rest[i+len(m.open):], m.close, true
			continue
		}
		code.WriteString(rest[:i])
		comment = true
		if m.close == "" {
			break
		}
		rest, st.close = rest[i+len(m.open):], m.close
	}
	got := strings.TrimRight(code.String(), " \t")
	switch {
	case strings.TrimSpace(got) != "":
		if s.docstring {
			st.cont = strings.ContainsAny(got[len(got)-1:], `\,=+%`)
		}
		return got, false
	case comment:
		return "", true
	default:
		return line, false
	}
}

// track follows the brackets of code, outside strings, for docstrings.
func (s syntax) track(code string, st *state) {
	if !s.docstring {
		return
	}
	var quote byte
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case quote != 0 && c == '\\':
			i++
		case quote != 0 && c == quote:
			quote = 0
		case quote != 0:
		case strings.IndexByte(s.quotes, c) >= 0:
			quote = c
		case strings.IndexByte("([{", c) >= 0:
			st.depth++
		case strings.IndexByte(")]}", c) >= 0 && st.depth > 0:
			st.depth--
		}
	}
}

// marker is a comment's or string block's marker, the close marker of a
// block, and whether the block is a string.
type marker struct {
	open, close string
	str         bool
}

// next returns where the first comment or string block in text outside
// strings starts, and its marker. statement tells whether text starts a
// statement.
func (s syntax) next(text string, statement bool) (int, marker) {
	first := len(text) - len(strings.TrimLeft(text, " \t"))
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		if quote != 0 {
			switch c {
			case '\\':
				i++
			case quote:
				quote = 0
			}
			continue
		}
		for _, b := range s.blocks {
			if strings.HasPrefix(text[i:], b[0]) {
				return i, marker{b[0], b[1], s.docstring && (!statement || i != first)}
			}
		}
		for _, m := range s.line {
			if strings.HasPrefix(text[i:], m) && (m != "#" || i == 0 || text[i-1] == ' ' || text[i-1] == '\t') &&
				(!s.attribute || !strings.HasPrefix(text[i:], "#[")) {
				return i, marker{open: m}
			}
		}
		if strings.IndexByte(s.quotes, c) >= 0 {
			quote = c
		}
	}
	return -1, marker{}
}
