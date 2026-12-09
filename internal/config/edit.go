package config

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// Doc is a config file's text, changed in place one value at a time: each
// change rewrites only the bytes it must, so comments, order, blank lines and
// unknown keys stay as they were. A Doc is never changed; changes return a new one.
type Doc struct {
	data []byte
	tree map[string]any
	idx  docIndex
	eol  string // the file's line ending, used for every line added
}

// ParseDoc reads data as a Doc, refusing what is not TOML.
func ParseDoc(data []byte) (*Doc, error) {
	tree := map[string]any{}
	if err := toml.Unmarshal(data, &tree); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	eol := "\n"
	if i := bytes.IndexByte(data, '\n'); i > 0 && data[i-1] == '\r' {
		eol = "\r\n"
	}
	return &Doc{data: data, tree: tree, idx: indexDoc(data), eol: eol}, nil
}

// Bytes returns the document's text.
func (d *Doc) Bytes() []byte { return d.data }

// Value returns the decoded value at path, such as "hosts[1].token" or
// `collect.aliases."~/code/app"`, and whether it is set.
func (d *Doc) Value(path string) (any, bool) {
	var cur any = d.tree
	for _, s := range splitPath(path) {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[s.name]; !ok {
			return nil, false
		}
		if s.index < 0 {
			continue
		}
		arr, ok := cur.([]any)
		if !ok || s.index >= len(arr) {
			return nil, false
		}
		cur = arr[s.index]
	}
	return cur, true
}

// Entries returns the number of entries of the array table base, such as "hosts".
func (d *Doc) Entries(base string) int {
	v, _ := d.Value(base)
	arr, _ := v.([]any)
	return len(arr)
}

// Set returns d with the value at path set to v: a string, bool, int,
// int64, []string, or map[string]string for a table of strings. A missing
// key goes at the end of its table, a missing table after its parent's.
func (d *Doc) Set(path string, v any) (*Doc, error) {
	if m, ok := v.(map[string]string); ok {
		return d.setMap(path, m)
	}
	if old, ok := d.Value(path); ok && reflect.DeepEqual(old, normalize(v)) {
		return d, nil
	}
	text, err := encodeValue(v)
	if err != nil {
		return nil, err
	}
	if k, ok := d.idx.key(path); ok {
		if lit, ok := literal(d.data[k.value[0]:k.value[1]], v); ok {
			text = lit
		}
		return d.splice(k.value[0], k.value[1], text)
	}
	return d.insert(path, text)
}

// setMap changes the table at path key by key to hold m.
func (d *Doc) setMap(path string, m map[string]string) (*Doc, error) {
	old, _ := d.Value(path)
	oldMap, _ := old.(map[string]any)
	next, err := d, error(nil)
	for _, k := range slices.Sorted(maps.Keys(oldMap)) {
		if _, keep := m[k]; !keep {
			if next, err = next.Delete(joinKey(path, k)); err != nil {
				return nil, err
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if next, err = next.Set(joinKey(path, k), m[k]); err != nil {
			return nil, err
		}
	}
	return next, nil
}

// insert adds the missing key path with the value text.
func (d *Doc) insert(path, text string) (*Doc, error) {
	parent, name := splitLast(path)
	if k, ok := d.idx.key(parent); ok {
		if d.data[k.value[1]-1] != '}' {
			return nil, fmt.Errorf("%s is not a table", parent)
		}
		return d.insertInline(k, name+" = "+text)
	}
	if t, ok := d.idx.table(parent); ok {
		return d.splice(t.end, t.end, d.indent(parent)+name+" = "+text+"\n")
	}
	if k, ok := d.idx.dotted(parent); ok {
		return d.splice(k.line[1], k.line[1], d.indent(k.table)+relative(path, k.table)+" = "+text+"\n")
	}
	if parent == "" {
		at := d.idx.rootEnd(len(d.data))
		if len(d.idx.tables) > 0 && at == d.idx.tables[0].header[0] {
			at = commentsAbove(d.data, at) // they lead the first table
		}
		return d.splice(at, at, d.indent("")+name+" = "+text+"\n")
	}
	if strings.HasSuffix(parent, "]") {
		return nil, fmt.Errorf("no entry %s", parent)
	}
	at := d.idx.newTableAt(parent, len(d.data))
	return d.splice(at, at, "\n["+parent+"]\n"+name+" = "+text+"\n")
}

// indent is the indentation of the last key written in table, or none.
func (d *Doc) indent(table string) string {
	in := ""
	for _, k := range d.idx.keys {
		if k.table == table && !k.inline {
			in = string(d.data[k.line[0]:k.start])
		}
	}
	return in
}

// insertInline adds the key-value kv to the inline table that is k's value.
func (d *Doc) insertInline(k keySpan, kv string) (*Doc, error) {
	open, end := k.value[0], k.value[1]-1
	if strings.TrimSpace(string(d.data[open+1:end])) == "" {
		return d.splice(open, end+1, "{ "+kv+" }")
	}
	at := end
	for at > open && isSpace(d.data[at-1]) {
		at--
	}
	if d.data[at-1] == ',' {
		return d.splice(at, at, " "+kv)
	}
	return d.splice(at, at, ", "+kv)
}

// Delete returns d without the key or table at path, or d itself when path
// is not set. A table goes with its subtables, the comments right above and
// after it, and one blank line beside it.
func (d *Doc) Delete(path string) (*Doc, error) {
	if k, ok := d.idx.key(path); ok {
		if k.inline {
			return d.deleteInline(k)
		}
		return d.splice(k.line[0], k.line[1], "")
	}
	if t, ok := d.idx.table(path); ok {
		start, end := commentsAbove(d.data, t.header[0]), commentsBelow(d.data, d.idx.regionEnd(path))
		switch {
		case bytes.HasPrefix(d.data[end:], []byte(d.eol)):
			end += len(d.eol)
		case end == len(d.data) && strings.HasSuffix(string(d.data[:start]), d.eol+d.eol):
			start -= len(d.eol)
		}
		return d.splice(start, end, "")
	}
	if k, ok := d.idx.dotted(path); ok {
		next, err := d.Delete(k.path)
		if err != nil {
			return nil, err
		}
		return next.Delete(path)
	}
	return d, nil
}

// deleteInline removes k and a comma beside it from its inline table.
func (d *Doc) deleteInline(k keySpan) (*Doc, error) {
	start, end := k.start, k.value[1]
	if j := skipSpace(d.data, end); j < len(d.data) && d.data[j] == ',' {
		return d.splice(start, skipSpace(d.data, j+1), "")
	}
	i := start
	for i > 0 && isSpace(d.data[i-1]) {
		i--
	}
	if d.data[i-1] == ',' {
		start = i - 1
	}
	return d.splice(start, end, "")
}

// AppendEntry returns d with a new, empty entry of the array table base
// after its last one, and the new entry's path, such as "hosts[2]".
func (d *Doc) AppendEntry(base string) (*Doc, string, error) {
	if _, ok := d.idx.key(base); ok {
		return nil, "", fmt.Errorf("%s is an inline array; edit it in the file", base)
	}
	n := d.Entries(base)
	at := d.idx.newTableAt(base, len(d.data))
	if n > 0 {
		at = d.idx.regionEnd(fmt.Sprintf("%s[%d]", base, n-1))
	}
	next, err := d.splice(at, at, "\n[["+base+"]]\n")
	return next, fmt.Sprintf("%s[%d]", base, n), err
}

// splice returns d with data[from:to] replaced by text, its line breaks in
// the file's ending, starting a new line for text after a last line without one.
func (d *Doc) splice(from, to int, text string) (*Doc, error) {
	if from == len(d.data) && from > 0 && d.data[from-1] != '\n' {
		text = "\n" + text
	}
	text = strings.ReplaceAll(text, "\n", d.eol)
	out := slices.Concat(d.data[:from], []byte(text), d.data[to:])
	next, err := ParseDoc(out)
	if err != nil {
		return nil, errors.New("the change would break the file's TOML; edit it in the file")
	}
	return next, nil
}

// keySpan is where a key-value is written.
type keySpan struct {
	path   string
	table  string // the table that holds the line: its header's path, or the inline table's
	start  int    // the key's first byte
	line   [2]int // from the start of the key's line to after the value's line
	value  [2]int
	inline bool // inside an inline table
}

// tableSpan is where a table header is written.
type tableSpan struct {
	path   string
	header [2]int // the header line
	end    int    // after its last key's line, or after the header
}

// docIndex is every key and table header of a document, in order.
type docIndex struct {
	keys   []keySpan
	tables []tableSpan
}

func (ix docIndex) key(path string) (keySpan, bool) {
	for _, k := range ix.keys {
		if k.path == path {
			return k, true
		}
	}
	return keySpan{}, false
}

func (ix docIndex) table(path string) (tableSpan, bool) {
	for _, t := range ix.tables {
		if t.path == path {
			return t, true
		}
	}
	return tableSpan{}, false
}

// dotted returns the last key under path written as a dotted key of a table
// above it, such as "remote.webhook" in [pipeline] for "pipeline.remote".
func (ix docIndex) dotted(path string) (keySpan, bool) {
	var found keySpan
	ok := false
	for _, k := range ix.keys {
		if path != "" && !k.inline && strings.HasPrefix(k.path, path+".") && under(path, k.table) {
			found, ok = k, true
		}
	}
	return found, ok
}

// rootEnd is after the last key before the first table header, or at the
// first header, or size.
func (ix docIndex) rootEnd(size int) int {
	at := size
	if len(ix.tables) > 0 {
		at = ix.tables[0].header[0]
	}
	for _, k := range ix.keys {
		if k.table == "" && !k.inline {
			at = k.line[1]
		}
	}
	return at
}

// regionEnd is after the last line of the table path and its subtables.
func (ix docIndex) regionEnd(path string) int {
	end := 0
	for _, t := range ix.tables {
		if t.path == path || under(t.path, path) {
			end = max(end, t.end)
		}
	}
	return end
}

// newTableAt is where a new table path goes: after the closest table above
// it, or at size.
func (ix docIndex) newTableAt(path string, size int) int {
	for a, _ := splitLast(path); a != ""; a, _ = splitLast(a) {
		if _, ok := ix.table(a); ok {
			return ix.regionEnd(a)
		}
	}
	return size
}

// under reports whether path is below table, which "" is the root of.
func under(path, table string) bool {
	return table == "" && path != "" || strings.HasPrefix(path, table+".") || strings.HasPrefix(path, table+"[")
}

// relative is path without its table's prefix.
func relative(path, table string) string {
	if table == "" {
		return path
	}
	return strings.TrimPrefix(path, table+".")
}

// docIndexer builds a docIndex.
type docIndexer struct {
	data   []byte
	idx    docIndex
	arrays map[string]int // array table path -> entries so far
	table  string         // path of the current table
}

func indexDoc(data []byte) docIndex {
	x := &docIndexer{data: data, arrays: map[string]int{}}
	var p unstable.Parser
	p.Reset(data)
	for p.NextExpression() {
		n := p.Expression()
		switch n.Kind {
		case unstable.Table, unstable.ArrayTable:
			x.header(n)
		case unstable.KeyValue:
			x.keyValue(n, x.table, false)
		}
	}
	return x.idx
}

func (x *docIndexer) header(n *unstable.Node) {
	names, first, last := keyNames(n.Key())
	path := x.resolve(names)
	if n.Kind == unstable.ArrayTable {
		base := joinKey(x.resolve(names[:len(names)-1]), names[len(names)-1])
		path = fmt.Sprintf("%s[%d]", base, x.arrays[base])
		x.arrays[base]++
	}
	start, end := lineStart(x.data, first), lineEnd(x.data, last)
	x.idx.tables = append(x.idx.tables, tableSpan{path: path, header: [2]int{start, end}, end: end})
	x.table = path
}

func (x *docIndexer) keyValue(n *unstable.Node, table string, inline bool) {
	names, start, keyEnd := keyNames(n.Key())
	path := table
	for _, name := range names {
		path = joinKey(path, name)
	}
	end := int(n.Raw.Offset + n.Raw.Length)
	valStart := skipSpace(x.data, keyEnd)
	valStart = skipSpace(x.data, valStart+1) // past the '='
	k := keySpan{path: path, table: table, start: start, inline: inline,
		line: [2]int{lineStart(x.data, start), lineEnd(x.data, end)}, value: [2]int{valStart, end}}
	x.idx.keys = append(x.idx.keys, k)
	if t := len(x.idx.tables) - 1; !inline && t >= 0 && table != "" {
		x.idx.tables[t].end = k.line[1]
	}
	if v := n.Value(); v.Kind == unstable.InlineTable {
		it := v.Children()
		for it.Next() {
			if it.Node().Kind == unstable.KeyValue {
				x.keyValue(it.Node(), path, true)
			}
		}
	}
}

// resolve joins header names into a path, pointing array tables at their
// latest entry.
func (x *docIndexer) resolve(names []string) string {
	path := ""
	for _, name := range names {
		path = joinKey(path, name)
		if n, ok := x.arrays[path]; ok {
			path = fmt.Sprintf("%s[%d]", path, n-1)
		}
	}
	return path
}

// keyNames returns a key's names, where its first part starts and where
// its last part ends.
func keyNames(it unstable.Iterator) (names []string, start, end int) {
	start = -1
	for it.Next() {
		n := it.Node()
		names = append(names, string(n.Data))
		if start < 0 {
			start = int(n.Raw.Offset)
		}
		end = int(n.Raw.Offset + n.Raw.Length)
	}
	return names, start, end
}

func lineStart(data []byte, i int) int {
	for i > 0 && data[i-1] != '\n' {
		i--
	}
	return i
}

func lineEnd(data []byte, i int) int {
	if j := slices.Index(data[i:], '\n'); j >= 0 {
		return i + j + 1
	}
	return len(data)
}

// commentsAbove is the start of the comment lines right above the line at i,
// or i when there are none.
func commentsAbove(data []byte, i int) int {
	for i > 0 {
		prev := lineStart(data, i-1)
		if !isComment(data[prev:i]) {
			break
		}
		i = prev
	}
	return i
}

// commentsBelow is the end of the comment lines from i on, or i when there
// are none or they lead a table header.
func commentsBelow(data []byte, i int) int {
	j := i
	for j < len(data) && isComment(data[j:lineEnd(data, j)]) {
		j = lineEnd(data, j)
	}
	if bytes.HasPrefix(bytes.TrimLeft(data[j:], " \t"), []byte("[")) {
		return i
	}
	return j
}

func isComment(line []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(line, " \t"), []byte("#"))
}

func skipSpace(data []byte, i int) int {
	for i < len(data) && isSpace(data[i]) {
		i++
	}
	return i
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' }

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// joinKey adds name to path, quoting it unless it is a bare key.
func joinKey(path, name string) string {
	if !bareKey.MatchString(name) {
		name = quote(name)
	}
	return join(path, name)
}

// step is one name of a path, with the array index after it or -1.
type step struct {
	name  string
	index int
}

// splitPath splits a path into its steps, unquoting quoted names.
func splitPath(path string) []step {
	var steps []step
	for path != "" {
		seg, rest := nextSegment(path)
		s := step{name: seg, index: -1}
		if i := strings.LastIndexByte(seg, '['); i > 0 && strings.HasSuffix(seg, "]") && !strings.HasSuffix(seg, `"`) {
			if n, err := strconv.Atoi(seg[i+1 : len(seg)-1]); err == nil {
				s = step{name: seg[:i], index: n}
			}
		}
		if unq, err := strconv.Unquote(s.name); err == nil && strings.HasPrefix(s.name, `"`) {
			s.name = unq
		}
		steps = append(steps, s)
		path = rest
	}
	return steps
}

// nextSegment returns the first dot-separated segment of path, quotes
// respected, and the rest after the dot.
func nextSegment(path string) (seg, rest string) {
	quoted := false
	for i := 0; i < len(path); i++ {
		switch c := path[i]; {
		case c == '\\' && quoted:
			i++
		case c == '"':
			quoted = !quoted
		case c == '.' && !quoted:
			return path[:i], path[i+1:]
		}
	}
	return path, ""
}

// splitLast returns path's parent and its last segment.
func splitLast(path string) (parent, last string) {
	for rest := path; rest != ""; {
		seg, next := nextSegment(rest)
		if next == "" {
			return strings.TrimSuffix(path[:len(path)-len(seg)], "."), seg
		}
		rest = next
	}
	return "", ""
}

// normalize turns v into the type decoding gives it.
func normalize(v any) any {
	switch v := v.(type) {
	case int:
		return int64(v)
	case []string:
		out := make([]any, len(v))
		for i, s := range v {
			out[i] = s
		}
		return out
	}
	return v
}

// encodeValue writes v as a TOML value.
func encodeValue(v any) (string, error) {
	switch v := v.(type) {
	case string:
		return quote(v), nil
	case bool:
		return strconv.FormatBool(v), nil
	case int:
		return strconv.Itoa(v), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case []string:
		parts := make([]string, len(v))
		for i, s := range v {
			parts[i] = quote(s)
		}
		return "[" + strings.Join(parts, ", ") + "]", nil
	}
	return "", fmt.Errorf("cannot write a %T to the config", v)
}

// literal writes v as a literal string when old is one and v can be.
func literal(old []byte, v any) (string, bool) {
	s, ok := v.(string)
	if !ok || len(old) < 2 || old[0] != '\'' || old[1] == '\'' || strings.ContainsRune(s, '\'') {
		return "", false
	}
	if strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", false
	}
	return "'" + s + "'", true
}

// quote writes s as a TOML basic string.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
