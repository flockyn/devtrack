// Package pipeline runs the daily stages: collect, look up, push, summarize and send.
//
// # Lookup
//
// [Lookup] finds the merge and pull requests of the day's branches, the
// distinct remote and branch pairs in the events, on every configured code
// host. [NewLookup] builds it from the [[hosts]] sections and the schedule.
//
// A host with requires_vpn is checked first with a TCP dial to its URL.
// While it is unreachable the lookup checks again every minute until the
// schedule's wait_deadline on the day of the run; then it skips that host and
// goes on with the rest. With an output.Asker set, the user is asked once
// whether to keep waiting, and may skip the host at once; no answer means
// keep waiting. Skip turns the whole lookup off.
//
// Every skipped host, and a skipped lookup, adds a note to the [Result], so
// the events can be pushed without that host's requests and the gap recorded.
// The dial and the clock are fields, so tests replace them.
package pipeline
