// Package archive compresses a finished year of logs and events into a zip.
//
// An [Archiver] works on the log repo with the [archive] settings. A year's
// files are logs/<year>/ and events/<year>/, as include lists them: report
// files sit under their ISO year, so the week of Monday 29 December 2025 is
// archived with 2026, and day files under their calendar year, remote mode
// files, change records and generated lines included. The zip's path is the
// name pattern rendered for the year, archive/<year>.zip by default.
//
// [Archiver.Run] pulls the log repo, zips the year's files and writes the
// zip, then reopens it and checks that it holds exactly those files, each
// with the SHA-256 of its original. A zip that fails the check is deleted
// and the originals stay, so a later run tries again. With remove_originals
// it then deletes the originals and the directories they leave empty; Git
// history keeps them. It commits the zip and the removals as
// "chore: archive <year>" and pushes. With send_to_outputs it hands the zip
// to every output that is an output.Archiver, going on past failures. Last,
// it deletes the local store's day files of the year and before that are
// older than local_retention days and that the log repo holds, every event
// by id, or that were pushed (logrepo.Repo.Pushed); 0 deletes them at once.
// Unpushed days always stay.
//
// [Archiver.Plan] returns what Run would write, remove and delete, reading
// the log repo as it is and changing nothing; it is the dry run. Both refuse
// a year whose last ISO week, the one with 28 December, has not ended
// ([ErrNotOver]), and leave a year alone whose zip exists ([ErrArchived]).
//
// [Archiver.Auto] runs in the daily pipeline: unless the archive is off, it
// archives the year before the run's once [Due] says so, at the end of its
// last ISO week plus the grace period. Once the zip exists in the log repo
// it only deletes the local days that have outlived local_retention.
//
// The zip is then the year's only copy: [Archiver.Archived] tells the log
// repo's sync to leave the year's days out, and [Archiver.Zip] lets the
// commands refuse notes and daily runs for them.
package archive
