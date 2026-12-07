package diffs

import (
	"path"
	"strings"
)

// syntax is how a language writes comments.
type syntax struct {
	line         []string    // line comment markers
	blocks       [][2]string // block comment markers, open and close
	blockAtStart bool        // a block opens only at the start of a line, as a docstring does
	docblock     bool        // a line starting with "*" continues a block comment
	quotes       string      // string quote characters, inside which nothing is a comment
}

var (
	cLike  = syntax{line: []string{"//"}, blocks: [][2]string{{"/*", "*/"}}, docblock: true, quotes: "\"'`"}
	css    = syntax{blocks: [][2]string{{"/*", "*/"}}, docblock: true, quotes: "\"'"}
	hash   = syntax{line: []string{"#"}, quotes: "\"'"}
	python = syntax{line: []string{"#"}, blocks: [][2]string{{`"""`, `"""`}, {`'''`, `'''`}}, blockAtStart: true, quotes: "\"'"}
	dash   = syntax{line: []string{"--"}, blocks: [][2]string{{"/*", "*/"}}, quotes: "\"'"}
	markup = syntax{blocks: [][2]string{{"<!--", "-->"}}}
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
		".cpp", ".cxx", ".hpp", ".cs", ".swift", ".rs", ".scala", ".dart", ".php", ".groovy", ".gradle", ".scss",
		".less", ".proto")
	add(css, ".css")
	add(hash, ".rb", ".sh", ".bash", ".zsh", ".yaml", ".yml", ".toml", ".pl", ".r", ".ps1", ".tf", ".hcl", ".mk",
		".cmake", "dockerfile", "makefile")
	add(python, ".py", ".pyi")
	add(dash, ".sql", ".lua", ".hs")
	add(markup, ".html", ".htm", ".xhtml", ".xml", ".vue", ".svelte", ".svg")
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

// stripComments returns hunks without their comment-only lines, trailing
// comments cut from code lines and hunks left empty dropped, and how many
// comment-only lines it left out. Hunks of a file of an unknown language are
// returned as they are.
func stripComments(p string, hunks []string) ([]string, int) {
	s, ok := languageOf(p)
	if !ok {
		return hunks, 0
	}
	var out, hunk []string
	comments := 0
	var open [2]string // the open block's close marker, of removed and added lines
	flush := func() {
		if len(hunk) > 1 {
			out = append(out, hunk...)
		}
	}
	for _, h := range hunks {
		if !strings.HasPrefix(h, "+") && !strings.HasPrefix(h, "-") {
			flush()
			hunk, open = []string{h}, [2]string{}
			continue
		}
		side := 0
		if h[0] == '+' {
			side = 1
		}
		code, comment := s.strip(h[1:], &open[side])
		if comment {
			comments++
			continue
		}
		hunk = append(hunk, h[:1]+code)
	}
	flush()
	return out, comments
}

// strip returns line without its comments, and whether the line held only
// comments. open is the close marker of a block comment the line starts
// in, or "", and is updated for the next line.
func (s syntax) strip(line string, open *string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if *open == "" && s.docblock && (trimmed == "*" || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "*/")) {
		return "", true
	}
	var code strings.Builder
	rest, comment := line, *open != ""
	for rest != "" {
		if *open != "" {
			comment = true
			i := strings.Index(rest, *open)
			if i < 0 {
				break
			}
			rest, *open = rest[i+len(*open):], ""
			continue
		}
		i, marker, closer := s.next(rest, code.Len() == 0 && rest == line)
		if i < 0 {
			code.WriteString(rest)
			break
		}
		code.WriteString(rest[:i])
		comment = true
		if closer == "" {
			break
		}
		rest, *open = rest[i+len(marker):], closer
	}
	got := strings.TrimRight(code.String(), " \t")
	switch {
	case strings.TrimSpace(got) != "":
		return got, false
	case comment:
		return "", true
	default:
		return line, false
	}
}

// next returns where the first comment in text outside strings starts, its
// marker and, for a block comment, its close marker. atStart tells whether
// text is the start of the line.
func (s syntax) next(text string, atStart bool) (int, string, string) {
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
			if strings.HasPrefix(text[i:], b[0]) && (!s.blockAtStart || atStart && i == first) {
				return i, b[0], b[1]
			}
		}
		for _, m := range s.line {
			if strings.HasPrefix(text[i:], m) && (m != "#" || i == 0 || text[i-1] == ' ' || text[i-1] == '\t') {
				return i, m, ""
			}
		}
		if strings.IndexByte(s.quotes, c) >= 0 {
			quote = c
		}
	}
	return -1, "", ""
}
