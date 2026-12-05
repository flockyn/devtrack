// Package schtasks schedules the daily run on Windows with a Task Scheduler
// task named devtrack-daily. It renders the task's XML from an embedded
// template, writes it UTF-16 encoded to the state directory, registers it
// with schtasks /Create /XML and deletes the file again.
//
// The task has one weekly calendar trigger on the configured days. Task
// Scheduler has no per-task time zone here, so the time and days are moved to
// the system zone at install time; a DST change between the two zones moves
// the run until the next install. The trigger starts at the next run, so
// registering never counts as a missed start, and StartWhenAvailable runs a
// start missed while the machine slept or was off as soon as it can. The
// task runs only while the user is logged on, so no password is stored, and
// also on battery. It starts devtrack through conhost.exe --headless, so no
// console window opens, and its output is discarded.
//
// [Bot] keeps devtrack bot running with a hidden task named devtrack-bot,
// registered the same way. It starts at the user's logon and once at
// install, has no time limit, and Task Scheduler restarts it a minute after
// it fails.
package schtasks
