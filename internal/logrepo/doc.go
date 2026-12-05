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
// mode and are never written.
//
// After a successful push the given day and the time the sync started are
// recorded as the checkpoint in the state dir. The checkpoint day is read
// again on the next sync, so events recorded after a push still go out. An
// earlier day is read again when its file changed after the recorded start,
// less two seconds for coarse file times and clock steps, so entries added to
// a past day and corrections, which go to the corrected note's day, still go
// out; a write during a sync is caught by the next one. A day read again
// without changes appends nothing and makes no commit. A failed push leaves
// the checkpoint, so missed days are caught up next time. LastPush reads the
// recorded start time back, the zero time before the first push.
package logrepo
