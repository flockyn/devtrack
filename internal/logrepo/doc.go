// Package logrepo syncs events and reports with the user's log repository.
//
// Sync clones the remote into the configured path when no repository is
// there, then copies each store day from the checkpoint day through the given
// day into events/YYYY/MM/DD.jsonl: lines already in the file are kept and
// only events whose id it lacks are appended. It commits the changed files,
// pushes, and on a rejected push rebases on the remote and tries again. Day
// files are marked merge=union in the clone's local attributes, so a rebase
// over another machine's lines of the same day never conflicts; readers drop
// repeated ids. A rebase that conflicts on any other file is aborted and the
// sync fails. Files named DD.remote.jsonl belong to remote mode and are never
// written.
//
// After a successful push the given day is recorded as the checkpoint in the
// state dir. The checkpoint day is read again on the next sync, so events
// recorded after a push still go out, and a failed push leaves the
// checkpoint, so missed days are caught up next time.
package logrepo
