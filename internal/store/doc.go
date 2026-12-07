// Package store appends events to the local JSONL store and reads them back.
//
// Events live under the data dir in one file per day, events/YYYY/MM/DD.jsonl,
// where the day is the calendar day in the store's time zone. A note
// correction is filed on its note's day. Files are only ever appended to,
// with LF line endings, while holding the cross-process lock
// events.lock in the state dir; each append is a single write of whole lines,
// and a torn last line left by a crash is ended first, so it cannot swallow
// the next event.
//
// Reading a day takes the same lock, skips lines that are not valid v1
// events, fails on an event of a newer version with a request to update
// devtrack, keeps the first copy of each id, applies note_updated and
// note_removed in file order, and sorts the result by time, then id. Find
// reads every day file that way and keeps the events whose id has a prefix.
// Days lists the days in a range that have a day file, and Raw returns a
// day's valid events in file order without repeated ids or folding. Remove
// deletes a day's file, and its diffs file, under the same lock.
//
// A day's records of commit changes (see package diffs) live next to its
// day file in DD.diffs.jsonl, appended under the same lock; Diffs reads them
// back as diffs.Decode does. The diffs file is not a day file: Days and the
// event readers leave it out.
package store
