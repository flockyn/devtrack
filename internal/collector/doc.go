// Package collector turns Git hook invocations and manual entries into events.
//
// # Manual entries
//
// Every way of adding a manual entry (command-line text, the editor and
// piped lines) goes through [ParseEntry], one line per entry:
//
//	@ Sprint planning 10:00-11:00 #shop
//
// A leading "@" makes a meeting, "!" a blocker and ">" a next step; plain
// text is work. Trailing tokens, in any order, set the time range
// ("HH:MM-HH:MM", start before end) and the project ("#name"). A "#" token
// of digits only, such as "#123", is an issue reference and stays in the
// text.
//
// When redaction is enabled, a [Redactor] masks the configured patterns in
// the text before the note is stored.
package collector
