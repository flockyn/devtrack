// Package tui is the terminal user interface for the day's entries: the
// Today view.
//
// The view lists a day's manual entries and Git events by the time they
// show, a note's range start or else the event's clock time. Its header names
// the open panel and has a strip of the day before, the open day and the day
// after, each with its number of entries. Under it a summary counts the day's
// entries per kind, meetings as their total time. Each row shows its kind in
// the kind's colour, its source and its project; a box under the list shows
// the selected entry and what can be done to it; on a short terminal the list
// scrolls to keep the selected entry in view. A status line above the key
// hints has the last outcome and, for the 7 days the daily run's record
// keeps, when it reported the open day.
//
// Left and right change the day, up and down select an entry. a opens a form
// with a field each for the kind, text, time range, project and date, checked
// on save, tab completing the kind and the projects Deps knows; i opens a
// one-line prompt in the same syntax as "devtrack add", coloured and parsed
// as it is typed by the same parser as the add, with the entry dimmed at its
// place in the list; tab completes its #project and ctrl+f moves it to the
// form, where esc goes back to the prompt. e opens the form on the selected manual entry and d deletes it once
// confirmed; the store keeps both as corrections, so the log stays
// append-only. p shows the day's report section beside the list, marking the
// line that came from the selected entry, or across the whole width on a
// terminal narrower than 100 columns. r and s show the log of a daily run for
// the day and the status in a panel that esc closes; ? lists the keys and q
// quits.
//
// OnlyForm is the form alone, for "devtrack add": saving or esc quits it.
//
// The view reads and runs nothing itself. Its Deps are functions the caller
// wires to the store, the entry parser and the pipeline, so tests drive the
// model with fakes. Styles come from lipgloss's default renderer, whose color
// profile follows the terminal and NO_COLOR; WithRenderer sets another one.
// Under NO_COLOR the view is plain text.
package tui
