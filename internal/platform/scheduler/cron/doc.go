// Package cron schedules the daily run with a line in the user's crontab,
// for systems without systemd user sessions. It adds, replaces and removes
// only its own line, marked with a trailing comment, and keeps every other
// line as it was. Cron does not run missed jobs; the next daily run catches
// up on the days it missed.
package cron
