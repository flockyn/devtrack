package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const positionDoc = `version = 1
a.b = 2

[collect]
roots = ["x"]

[[hosts]]
type = "gitlab"

[[hosts]]
type = "github"
[hosts.extra]
k = 1

[inline]
t = { x = 1, y = [{ z = 2 }] }
`

func TestIndexPositions(t *testing.T) {
	pos := indexPositions([]byte(positionDoc))
	assert.Equal(t, positions{
		"version":          1,
		"a.b":              2,
		"collect":          4,
		"collect.roots":    5,
		"hosts[0]":         7,
		"hosts[0].type":    8,
		"hosts[1]":         10,
		"hosts[1].type":    11,
		"hosts[1].extra":   12,
		"hosts[1].extra.k": 13,
		"inline":           15,
		"inline.t":         16,
		"inline.t.x":       16,
		"inline.t.y":       16,
		"inline.t.y[0].z":  16,
	}, pos)
}

func TestIndexPositionsStopsAtSyntaxError(t *testing.T) {
	pos := indexPositions([]byte("a = 1\n[b\nc = 2\n"))
	assert.Equal(t, positions{"a": 1}, pos)
}

func TestPositionsLineFallsBackToParent(t *testing.T) {
	pos := indexPositions([]byte(positionDoc))
	assert.Equal(t, 8, pos.line("hosts[0].type"))
	assert.Equal(t, 7, pos.line("hosts[0].token"))
	assert.Equal(t, 5, pos.line("collect.roots[3]"))
	assert.Equal(t, 0, pos.line("missing.key"))
	assert.Equal(t, 0, pos.line(""))
}

func TestPositionsAtFindsIndexedPath(t *testing.T) {
	pos := indexPositions([]byte(positionDoc))
	assert.Equal(t, "hosts[1].type", pos.at(11, []string{"hosts", "type"}))
	assert.Equal(t, "hosts.type", pos.at(99, []string{"hosts", "type"}))
}

func TestStripIndexes(t *testing.T) {
	assert.Equal(t, "a.b.c", stripIndexes("a[0].b[12].c"))
}
