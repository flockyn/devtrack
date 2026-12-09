// Package tui is the terminal user interface for the day's entries: the
// Today view.
//
// The view lists a day's manual entries and Git events by the time they
// show, a note's range start or else the event's clock time. Its header names
// the open panel and has a strip of the day before, the open day and the day
// after, each with its number of entries. Under it a summary counts the day's
// entries per kind, meetings as their total time. Each row shows its kind in
// the kind's colour, its source and its project; a box shows the selected
// entry and what can be done to it. A status line above the key hints has
// the last outcome and, for the 7 days the daily run's record keeps, when it
// reported the open day.
//
// Every view fills the terminal: the header on top, the status line and key
// hints on its last lines, and the body between them, padded or scrolled to
// fit, with a line saying how many lines are hidden above or below. The
// selected entry's box, the quick-add prompt or the form sit right above the
// footer, and the list over them scrolls to keep the selected entry in view;
// on a short terminal the box makes way for the list. Panels scroll with up,
// down, pgup, pgdn, home and end. Every view lays out again on a resize.
//
// Left and right change the day, up and down select an entry. a opens a form
// with a field each for the kind, text, time range, project and date, checked
// on save, tab completing the kind and the projects Deps knows; i opens a
// one-line prompt in the same syntax as "devtrack add", coloured and parsed as
// it is typed by the same parser as the add, with the entry dimmed at its place
// in the list; tab completes its #project and ctrl+f moves it to the form,
// where esc goes back to the prompt. e opens the form on the selected manual
// entry and d deletes it once confirmed; the store keeps both as corrections,
// so the log stays append-only. p shows the day's report section beside the
// list, marking the line that came from the selected entry and scrolling to
// keep it in view, or across the whole width on a terminal narrower than 100
// columns. r and s show the log of a daily run for the day and the status in a
// panel that esc closes; c opens Settings; ? lists the keys and q quits.
//
// Settings shows the config file's sections beside the selected one's keys,
// each pane as tall as the body and scrolling on its own, with a box about the
// selected key at the bottom of the keys and dialogs centred over both. Each
// key shows its value, or its default dimmed; a key is edited by its type: a
// text input checked as it is typed by the same rules as config validate, an
// on/off key, a choice, a list or table of lines, or the days to run. Plugin
// entries are added by kind, which asks for their required keys, and removed.
// Secrets show masked or as env:NAME and are never put in an input. Changes go
// to a copy of the file's text, changed in place; ctrl+s saves it once it is
// valid, asking first when the file changed on disk, and offers devtrack
// install after a change that needs it. A save calls Deps.Reload, so the Today
// view uses the new config at once. Leaving with unsaved changes, by esc or a
// first ctrl+c, asks to save, discard or stay. OnlySettings is Settings alone,
// for "devtrack config edit".
//
// OnlyForm is the form alone, for "devtrack add", as tall as its fields:
// saving or esc quits it.
//
// The view reads and runs nothing itself. Its Deps are functions the caller
// wires to the store, the entry parser, the pipeline and the config file, so tests drive the
// model with fakes. Styles come from lipgloss's default renderer, whose color
// profile follows the terminal and NO_COLOR; WithRenderer sets another one.
// Under NO_COLOR the view is plain text.
package tui
