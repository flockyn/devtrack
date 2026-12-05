// Package gitrepo is the output that commits the report to the log repo.
//
// It is always on and set up by the [log_repo] section rather than an
// [[outputs]] one. Publish commits the report file with the events and
// settings that the log repo's Write left, as "docs: <day>", and pushes. The
// lines the run generated go in the same commit, next to the day's events,
// for the day's next run to replace.
// Without a report it commits the events alone, as a plain sync would.
package gitrepo
