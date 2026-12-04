// Package output defines the output plugins that receive the daily report.
//
// An output that can ask the user questions, such as a chat bot, also
// implements [Asker]. The daily pipeline uses it, when one is configured, to
// ask whether to keep waiting for a code host behind a VPN that is not
// reachable, instead of waiting until the deadline unasked.
package output
