package config

import (
	"fmt"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"
)

// positions maps a key path, such as "hosts[1].token", to the line that
// defines it.
type positions map[string]int

// indexPositions records the line of every key and table header in data.
// It stops quietly at the first syntax error; decoding reports that error.
func indexPositions(data []byte) positions {
	idx := &indexer{pos: positions{}, arrays: map[string]int{}}
	var p unstable.Parser
	p.Reset(data)
	for p.NextExpression() {
		idx.expression(&p, p.Expression())
	}
	return idx.pos
}

type indexer struct {
	pos    positions
	arrays map[string]int // array table path -> number of entries so far
	table  string         // path of the current table header
}

func (x *indexer) expression(p *unstable.Parser, n *unstable.Node) {
	switch n.Kind {
	case unstable.Table:
		x.table = x.resolve(keyParts(n.Key()))
		x.record(x.table, p, n.Key())
	case unstable.ArrayTable:
		parts := keyParts(n.Key())
		base := join(x.resolve(parts[:len(parts)-1]), parts[len(parts)-1])
		x.table = fmt.Sprintf("%s[%d]", base, x.arrays[base])
		x.arrays[base]++
		x.record(x.table, p, n.Key())
	case unstable.KeyValue:
		x.keyValue(p, x.table, n)
	}
}

func (x *indexer) keyValue(p *unstable.Parser, table string, n *unstable.Node) {
	path := table
	for _, part := range keyParts(n.Key()) {
		path = join(path, part)
	}
	x.record(path, p, n.Key())
	x.value(p, path, n.Value())
}

// value indexes the keys inside inline tables, including those in arrays.
func (x *indexer) value(p *unstable.Parser, path string, v *unstable.Node) {
	switch v.Kind {
	case unstable.InlineTable:
		it := v.Children()
		for it.Next() {
			x.keyValue(p, path, it.Node())
		}
	case unstable.Array:
		it := v.Children()
		for i := 0; it.Next(); i++ {
			x.value(p, fmt.Sprintf("%s[%d]", path, i), it.Node())
		}
	}
}

func (x *indexer) record(path string, p *unstable.Parser, key unstable.Iterator) {
	if _, seen := x.pos[path]; seen || !key.Next() {
		return
	}
	x.pos[path] = p.Shape(key.Node().Raw).Start.Line
}

// resolve joins header parts into a path, pointing array tables at their
// latest entry.
func (x *indexer) resolve(parts []string) string {
	path := ""
	for _, part := range parts {
		path = join(path, part)
		if n, ok := x.arrays[path]; ok {
			path = fmt.Sprintf("%s[%d]", path, n-1)
		}
	}
	return path
}

func keyParts(it unstable.Iterator) []string {
	var parts []string
	for it.Next() {
		parts = append(parts, string(it.Node().Data))
	}
	return parts
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// line returns the line of path, or of its closest indexed parent, or 0.
func (pos positions) line(path string) int {
	for path != "" {
		if l, ok := pos[path]; ok {
			return l
		}
		path = parent(path)
	}
	return 0
}

// at returns the indexed path defined on line that matches key once array
// indexes are dropped, or key's dotted form when none does.
func (pos positions) at(line int, key []string) string {
	want := strings.Join(key, ".")
	for path, l := range pos {
		if l == line && stripIndexes(path) == want {
			return path
		}
	}
	return want
}

func parent(path string) string {
	if i := strings.LastIndexAny(path, ".["); i >= 0 {
		return path[:i]
	}
	return ""
}

func stripIndexes(path string) string {
	var b strings.Builder
	skip := false
	for _, r := range path {
		switch {
		case r == '[':
			skip = true
		case r == ']':
			skip = false
		case !skip:
			b.WriteRune(r)
		}
	}
	return b.String()
}
