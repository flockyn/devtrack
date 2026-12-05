// Package output defines the output plugins that receive the daily report.
//
// An [Output] gets the day's [Report]: the report file's path in the log
// repo, its whole content and the day's section, or no path when the run
// made no report. The
// gitrepo output is always on and comes first, so the report is committed
// before any other output sends it.
//
// An output that can ask the user questions, such as a chat bot, also
// implements [Asker]. The daily pipeline uses it, when one is configured, to
// ask whether to keep waiting for a code host behind a VPN that is not
// reachable, instead of waiting until the deadline unasked. An output that
// implements [Alerter] is told when a run fails or partly fails. An output
// that implements [Archiver] gets each year's verified archive zip.
package output
