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
	got := framed(20, 8).frame(screen{"head\n\n", "one\ntwo\n", "dock\n", "status\nkeys\n"})
	assert.Equal(t, []string{"head", "", "one", "two", "", "dock", "status", "keys"}, strings.Split(got, "\n"))
}

func TestFrameCutsABodyTallerThanItsRoom(t *testing.T) {
	got := framed(20, 5).frame(screen{"head\n", "one\ntwo\nthree\nfour\n", "dock\n", "keys\n"})
	assert.Equal(t, []string{"head", "one", "two", "dock", "keys"}, strings.Split(got, "\n"))
}

func TestFrameKeepsTheFootWhenNothingElseFits(t *testing.T) {
	got := framed(20, 3).frame(screen{"head\nmore\n", "body\n", "dock\n", "status\nkeys\n"})
	assert.Equal(t, []string{"head", "status", "keys"}, strings.Split(got, "\n"))
	assert.Equal(t, []string{"keys"}, strings.Split(framed(20, 1).frame(screen{"head\n", "", "", "status\nkeys\n"}), "\n"))
}

func TestFrameCutsLinesWiderThanTheTerminal(t *testing.T) {
	got := framed(10, 3).frame(screen{"a header that is long\n", "", "", "keys\n"})
	for _, l := range strings.Split(got, "\n") {
		assert.LessOrEqual(t, lipgloss.Width(l), 10, l)
	}
}

func TestFrameBeforeTheHeightIsKnownIsThePartsInOrder(t *testing.T) {
	assert.Equal(t, "head\nbody\ndock\nkeys", framed(0, 0).frame(screen{"head\n", "body\n", "dock\n", "keys\n"}))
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

// sizes are the terminal sizes every view is checked at.
var sizes = [][2]int{{60, 12}, {60, 24}, {60, 50}, {80, 12}, {80, 24}, {80, 50}, {120, 12}, {120, 24}, {120, 50}}

// assertFrame checks that view is exactly height lines, none wider than
// width, and ends with foot.
func assertFrame(t *testing.T, view string, width, height int, foot string) bool {
	t.Helper()
	got := strings.Split(view, "\n")
	if !assert.Len(t, got, height, "%dx%d:\n%s", width, height, view) {
		return false
	}
	for i, l := range got {
		assert.LessOrEqual(t, lipgloss.Width(l), width, "%dx%d, line %d: %q", width, height, i, l)
	}
	want := splitLines(foot)
	return assert.Equal(t, want, got[height-len(want):], "%dx%d: the footer is on the last lines:\n%s", width, height, view)
}
