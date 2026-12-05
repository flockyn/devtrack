// Package pipeline runs the daily stages: collect, look up, push, summarize and send.
//
// # Daily
//
// [Daily] is one run and the context its stages share. Collect reads the
// day's events from the store, lookup finds their merge and pull requests,
// and push syncs every unpushed day through the run's day to the log repo.
// Each stage logs one line with its duration. The changes and notes found
// are kept on the run and logged; nothing stores them yet.
//
// A failed collect or push stops the run. A failed lookup adds a note and
// the run goes on, so the events still reach the log repo; the error it
// returns then wraps [ErrPartial]. In remote mode the run stops after the
// push; calling the webhook is not supported yet. [Lock] keeps a second run
// from starting while one holds the lock file in the state dir. [RecordRun]
// keeps when the last run started and whether it ended ok, partial or failed
// in the state dir, and [ReadLastRun] reads it back.
//
// # Lookup
//
// [Lookup] finds the merge and pull requests of the day's branches, the
// distinct remote and branch pairs in the events, on the configured code
// hosts. [NewLookup] builds it from the [[hosts]] sections and the schedule.
// Each host is asked only about the branches whose remote it owns; a host
// that owns none of them is not asked at all, nor waited for.
//
// A host with requires_vpn is checked first with a TCP dial to its URL.
// While it is unreachable the lookup checks again every minute until the
// schedule's wait_deadline on the day of the run; then it skips that host and
// goes on with the rest. With an output.Asker set, the user is asked once
// whether to keep waiting, and may skip the host at once; no answer means
// keep waiting. When the wait starts it logs the host and the deadline, and
// once the host answers it logs that it is reachable; a host reachable at once
// logs neither. Skip turns the whole lookup off. Each host with ssl_verify =
// false logs a warning line before the lookup.
//
// Every skipped host, and a skipped lookup, adds a note to the [Result], so
// the events can be pushed without that host's requests and the gap recorded.
// The dial and the clock are fields, so tests replace them.
//
// # Report data
//
// [BuildDay] turns the day's events and changes into report data: notes by
// kind, and one task per repo with its request titles and commit subjects.
// A request belongs to the repo whose remote holds its URL; a repo without
// any request lists its branches as in progress. [NewMerger] builds the
// report merger from the [report] and [llm] sections.
package pipeline
