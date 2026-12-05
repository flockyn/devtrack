// Package event defines the activity events DevTrack records and their JSON
// form, one event per line of the local JSONL store.
//
// Every event carries "v": 1 and a deterministic id: the first 16 hex
// characters of a SHA-256 over the type, repo, SHA, ref, target, note kind and
// text, and the time in UTC. Replaying the same hook or note gives the same id,
// so readers drop the copy. Unknown fields are ignored, an unknown type is
// not valid, and Validate refuses a newer "v" with ErrNewerVersion.
//
// Manual notes are never rewritten in place. A note_removed or note_updated
// event points at the note's id and carries the note's time as target_time,
// so the store files it on the same day as the note.
package event
