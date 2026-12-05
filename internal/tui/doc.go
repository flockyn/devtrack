// Package tui is the terminal user interface for the day's entries: the
// Today view.
//
// The view lists a day's manual entries and Git events by the time they
// show, a note's range start or else the event's clock time. Left and right
// change the day, up and down select an entry. a opens a form with a field
// each for the kind, text, time range, project and date, checked on save, tab
// completing the kind and the projects Deps knows; i opens a one-line prompt
// in the same syntax as "devtrack add". e opens the form on the selected
// manual entry and d deletes it once confirmed; the store keeps both as
// corrections, so the log stays append-only. p, r and s show the day's report
// preview, the log of a daily run for the day and the status in a panel that
// esc closes; ? lists the keys and q quits.
//
// OnlyForm is the form alone, for "devtrack add": saving or esc quits it.
//
// The view reads and runs nothing itself. Its Deps are functions the caller
// wires to the store, the entry parser and the pipeline, so tests drive the
// model with fakes. Styles come from lipgloss's default renderer, whose color
// profile follows the terminal and NO_COLOR; WithRenderer sets another one.
package tui
