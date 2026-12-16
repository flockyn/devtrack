// Package logrepo syncs events and reports with the user's log repository.
//
// Sync clones the remote into the configured path when no repository is
// there; a leading ~ in the path means the home directory, and a path that is
// still not absolute fails the sync. A repository already there must have the
// configured remote as its origin, or the sync fails before writing. It then
// copies each store day from the checkpoint day through the given day, and
// each earlier day whose store file changed since the last successful sync
// started, into events/YYYY/MM/DD.jsonl: lines already in the file are kept
// and only events whose id it lacks are appended. It commits the changed
// files, pushes, and on a rejected push rebases on the remote and tries
// again. Day files are marked merge=union in the clone's local attributes, so
// a rebase over another machine's lines of the same day never conflicts;
// readers drop repeated ids. A rebase that conflicts on any other file is
// aborted and the sync fails. Files named DD.remote.jsonl belong to remote
// mode and are never written. Days of a year that Archived reports as
// archived are left out, so the year's zip stays its only copy.
//
// Each sync also replaces .devtrack/ with the repo's Settings, so files
// dropped from the settings are removed. Sync commits the events and the
// settings as "chore: events through <day>". Write and Commit split a sync
// in two, so the daily report can go in the same commit: Write writes the
// days and the settings without committing, and Commit writes the given
// files, commits them with what Write wrote under the given message, and
// pushes. Commit does nothing when Write found no days to write.
//
// A Repo with AlwaysCommit set commits and pushes on every sync, even when
// there is no day to write or nothing changed, with an empty commit when
// needed, and records the checkpoint as for any push. It is how a push
// trigger starts a report on every run. Without it nothing changed means no
// commit.
//
// After a successful push the given day and the time the sync started are
// recorded as the checkpoint in the state dir. The checkpoint day is read
// again on the next sync, so events recorded after a push still go out. An
// earlier day is read again when its file changed after the recorded start,
// less two seconds for coarse file times and clock steps, so entries added to
// a past day and corrections, which go to the corrected note's day, still go
// out; a write during a sync is caught by the next one. A day read again
// without changes appends nothing and makes no commit. A failed push, or a
// Write whose Commit failed or never came, leaves
// the checkpoint, so missed days are caught up next time. LastPush reads the
// recorded start time back, the zero time before the first push.
//
// # Commit changes
//
// With each day it writes, Write also appends the store's records of the
// day's commit changes (see package diffs) that the repo's
// events/YYYY/MM/DD.diffs.jsonl lacks, matched by repo and SHA, without why
// their mode applied, which stays on the workstation. The file falls under
// the merge=union rule like the day files, and readers keep one record per
// repo and SHA, so a day caught up later or written by two machines needs
// nothing more.
//
// # Change records
//
// A Repo with Changes set also writes the day's change records, the merge
// and pull requests a lookup found, to events/YYYY/MM/DD.changes.json next to
// the day file, replacing the file through a temporary one so a reader never
// sees it half written. It is one JSON object, not appended lines, so it is
// outside the merge=union rule and lies under events/ with the day files:
//
//	{
//	  "v": 1,
//	  "day": "2026-12-01",
//	  "changes": [
//	    {
//	      "repo": "app",
//	      "remote": "git@gitlab.example.com:team/app.git",
//	      "branch": "feature/login",
//	      "number": 12,
//	      "title": "Add login form",
//	      "state": "merged",
//	      "url": "https://gitlab.example.com/team/app/-/merge_requests/12",
//	      "pipeline": "success",
//	      "project": "Shop App"
//	    }
//	  ]
//	}
//
// v is the format version. Each record has the local repo's name, the remote
// and branch it was looked up for, and the request's number, title, state as
// the host gives it, web URL and pipeline or check status, empty when there
// is none, and the name of the project on the host, left out when the host
// gave none. A request found among the user's own has its project's remote and
// source branch, and its role: author, merger, closer or reviewer, with
// approved true when the user's review approved it; both are left out
// otherwise. A later lookup of the day replaces the records of the branches it
// looked up, those with no request included, and keeps the rest, so a host
// that was skipped or unreachable keeps its earlier records. A lookup that
// looked up no branch writes nothing. The file is committed with the events.
// A file of a newer version fails the sync with a request to update devtrack,
// rather than being rewritten as version 1; unknown fields are ignored.
//
// # Year-end archive
//
// For the year-end archive, Pull clones the repo when it is missing and
// rebases it on the remote's branch, Publish commits the changes under the
// given paths, removals included, and pushes, and Pushed picks the store
// days that are before the checkpoint day and unchanged since that sync, and
// Holds whether the log repo's day file has every event of a store day, so
// their local files can go.
package logrepo
