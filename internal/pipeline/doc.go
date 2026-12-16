// Package pipeline runs the daily stages: collect, look up, push, summarize and send.
//
// # Daily
//
// [Daily] is one run and the context its stages share. Collect reads the
// day's events from the store, leaving out the checkout events older
// versions recorded, and the day's records of commit changes, which
// summarize hands the LLM as context (see package report), lookup finds their merge and pull requests,
// push writes every unpushed day through the run's day to the log repo,
// summarize merges the day into its report file with the [Reporter], and
// outputs hands the report to each output. Each stage logs one line with its
// duration. The changes and notes found are kept on the run and logged. A
// run without a push leaves it out, as does one without outputs;
// [Daily.Run] without either is the report preview. A day without events
// makes no report, nor does a day with only checkouts.
//
// [Daily.UseLogRepo] connects a run to the log repo and publishes the
// report settings (the format's templates, the prompt and report.toml) to
// .devtrack/ with each push, so remote mode can make the same report. Each
// push also writes the changes found as the day's change records, each with
// the name of the repo whose events have its remote (see package logrepo). In
// local mode the push only writes the days, and the gitrepo output commits
// them with the settings and the report file in one commit, "docs: <day>",
// then pushes. In remote mode the push commits and pushes the days and the
// settings alone, then the webhook stage calls the remote webhook with the
// day (see package remote), and no output runs. With pipeline.remote.trigger
// "push" the webhook stage is skipped and logged as such: the log repo's push
// webhook starts the report in n8n instead. Every push then commits
// "chore: events through <day>", an empty commit when nothing changed, so
// every run starts its day's report. Without the push trigger nothing changed
// makes no commit. [Daily.UseOutputs] adds the [[outputs]] sections that have
// a plugin, logging the others as not supported yet, and makes the first one
// that is an output.Asker the lookup's. [Daily.UseRemote] then, in remote
// mode only, sets the webhook call, or the push trigger, and makes the lookup ask through the
// decision endpoint, the sibling path "decision" of the webhook URL, instead.
//
// The archive stage comes last in either mode: with [Daily.Archive] set, it
// archives the year before the run's day once it is due (see package
// archive) and logs how many files went into which zip.
//
// A failed collect, push or output stops the run. A failed archive makes the
// run partly failed. A failed lookup adds a
// note and a failed summary leaves the report out, and the run goes on, so
// the events still reach the log repo; the error it returns then wraps
// [ErrPartial]. A failed or partly failed run sends its error to every
// output that is an output.Alerter. [Lock] keeps a second run
// from starting while one holds the lock file in the state dir. [RecordRun]
// keeps when the last run started and whether it ended ok, partial or failed
// in the state dir, and [ReadLastRun] reads it back.
//
// With [Daily.State] set, a day whose report went out (its outputs in local
// mode, its webhook call in remote mode, even past a failed optional stage
// other than the summary) is recorded there as reported when its events were
// read, and [ReadReported] reads the records back; records older than 7 days
// before the day are dropped. The file is replaced whole; one that can't be
// read is logged and taken as empty, and one that can't be written makes the
// run partly failed. Before its own day, a run catches up, oldest first,
// every day of the 7 before it, outside the archived years, that has a record
// and whose events or diffs file changed after it, give or take 2 seconds: the
// day goes through the same stages but the archive, so local mode merges it
// into its section again and commits it, and remote mode pushes it and calls
// the webhook for it. A day whose report didn't go out is logged, keeps its
// old record for the next run, and makes the run partly failed. With the push
// trigger no day is caught up, since the run's push already names the changed
// days. A VPN host skipped by the user or the wait deadline on one day of the
// run is skipped at once on its other days.
//
// # Lookup
//
// [Lookup] finds the merge and pull requests of the day's branches, the
// distinct remote and branch pairs in the events, on the configured code
// hosts. [NewLookup] builds it from the [[hosts]] sections and the schedule.
// Each host is asked only about the branches whose remote it owns; a host
// that owns none of them is not asked at all, nor waited for, unless it has
// mine = true: such a host is also asked for the user's own requests of the
// day, after its branches, under the same wait. A request found both ways is
// kept once, as the branch lookup found it, and the branches of the user's own
// requests join Result.Looked. A request of a
// repo with an alias in the config gets that alias as its project name.
//
// A host with requires_vpn is checked first with a TCP dial to its URL.
// While it is unreachable the lookup checks again every minute until the
// schedule's wait_deadline on the day of the run; then it skips that host and
// goes on with the rest. An empty wait_deadline skips it without waiting. With an output.Asker set, the user is asked once
// whether to keep waiting, and may skip the host at once; no answer means
// keep waiting. When the wait starts it logs the host and the deadline, and
// once the host answers it logs that it is reachable; a host reachable at once
// logs neither. Skip turns the whole lookup off. Each host with ssl_verify =
// false logs a warning line before the lookup.
//
// Every skipped host, and a skipped lookup, adds a note to the [Result], so
// the events can be pushed without that host's requests and the gap recorded.
// Result.Looked lists the branches of the hosts that answered.
// The dial and the clock are fields, so tests replace them.
//
// # Report data
//
// [BuildDay] turns the day's events and changes into report data: notes by
// kind, and one task per repo, titled after its requests, with its commit
// subjects as lines. A request belongs to the repo of the first event with
// the remote it was looked up for, the repo its change record names, so a
// moved project's requests stay with its clone, else to the repo whose remote
// holds its URL; a repo lists its branches without a request of their own as
// in progress. A request of a project without events that day, and a request
// the user only reviewed or approved, is a task of its own under its project's
// name. Statuses are plain words: merged, waiting for review (opened), closed
// or in progress, then "checks passing" or "checks failing" for a pipeline
// that passed or failed, and nothing for any other pipeline; a request the
// user only reviewed is reviewed, or approved, whatever its state. A
// repo's task is timed from its first to its last Git event of the day, as
// wall clock times in the zone of the day passed in. Its project is the
// project name of its first request: the repo's alias when the config sets
// one, as the lookup names it, else the code host's name; without a request
// the report shows the repo's alias or folder name. [NewMerger] builds the
// report merger from the [report] and [llm] sections, and
// [NewReporter] adds the log repo path and the report filename.
// [Reporter.Merge] reads the day's report file from the log repo, or starts
// it from the format's file template, and returns it with the merged section
// in place.
package pipeline
