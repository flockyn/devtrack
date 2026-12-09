package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
)

// framed is a model of a terminal width by height.
func framed(width, height int) Model { return Model{cols: width, height: height} }

func TestFramePutsTheFootOnTheLastLinesAndPadsTheBody(t *testing.T) {
	got := framed(20, 8).frame("head\n\n", "one\ntwo\n", "dock\n", "status\nkeys\n")
	assert.Equal(t, []string{"head", "", "one", "two", "", "dock", "status", "keys"}, strings.Split(got, "\n"))
}

func TestFrameCutsABodyTallerThanItsRoom(t *testing.T) {
	got := framed(20, 5).frame("head\n", "one\ntwo\nthree\nfour\n", "dock\n", "keys\n")
	assert.Equal(t, []string{"head", "one", "two", "dock", "keys"}, strings.Split(got, "\n"))
}

func TestFrameKeepsTheFootWhenNothingElseFits(t *testing.T) {
	got := framed(20, 3).frame("head\nmore\n", "body\n", "dock\n", "status\nkeys\n")
	assert.Equal(t, []string{"head", "status", "keys"}, strings.Split(got, "\n"))
	assert.Equal(t, []string{"keys"}, strings.Split(framed(20, 1).frame("head\n", "", "", "status\nkeys\n"), "\n"))
}

func TestFrameCutsLinesWiderThanTheTerminal(t *testing.T) {
	got := framed(10, 3).frame("a header that is long\n", "", "", "keys\n")
	for _, l := range strings.Split(got, "\n") {
		assert.LessOrEqual(t, lipgloss.Width(l), 10, l)
	}
}

func TestFrameBeforeTheHeightIsKnownIsThePartsInOrder(t *testing.T) {
	assert.Equal(t, "head\nbody\ndock\nkeys", framed(0, 0).frame("head\n", "body\n", "dock\n", "keys\n"))
}

func TestRoomIsTheBodysLines(t *testing.T) {
	assert.Equal(t, 3, framed(80, 8).room("head\n\n", "dock\n", "status\nkeys\n"))
	assert.Equal(t, 0, framed(80, 3).room("head\n\n", "dock\n", "status\nkeys\n"))
	assert.Equal(t, 0, framed(80, 0).room("head\n", "", "keys\n"), "no height, no limit")
}

func TestScrollLinesShowsFromTopWithMarkers(t *testing.T) {
	lines := []string{"1", "2", "3", "4", "5", "6", "7", "8"}
	m := framed(80, 24)
	got, top := m.scrollLines(lines, 0, 4)
	assert.Equal(t, []string{"1", "2", "3", "  ↓ 5 more"}, got)
	assert.Equal(t, 0, top)

	got, top = m.scrollLines(lines, 2, 4)
	assert.Equal(t, []string{"  ↑ 2 more", "3", "4", "  ↓ 4 more"}, got)
	assert.Equal(t, 2, top)

	got, top = m.scrollLines(lines, 99, 4)
	assert.Equal(t, []string{"  ↑ 5 more", "6", "7", "8"}, got, "a top past the end shows the last lines")
	assert.Equal(t, 5, top)

	got, top = m.scrollLines(lines, -3, 0)
	assert.Equal(t, lines, got, "no room, no limit")
	assert.Equal(t, 0, top)
}
