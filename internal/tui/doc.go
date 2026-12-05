// Package tui is the terminal user interface for the day's entries: the
// Today view.
//
// The view lists a day's manual entries and Git events by the time they
// show, a note's range start or else the event's clock time. Arrow keys
// change the day; a opens a one-line prompt for an entry in the same syntax
// as "devtrack add"; p, r and s show the day's report preview, the log of a
// daily run for the day and the status in a panel that esc closes; ? lists
// the keys and q quits.
//
// The view reads and runs nothing itself. Its Deps are functions the caller
// wires to the store, the entry parser and the pipeline, so tests drive the
// model with fakes. Styles come from lipgloss's default renderer, whose color
// profile follows the terminal and NO_COLOR; WithRenderer sets another one.
package tui
