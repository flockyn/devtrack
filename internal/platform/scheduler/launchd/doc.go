// Package launchd schedules the daily run on macOS with a LaunchAgent. It
// renders com.github.flockyn.devtrack.daily.plist from an embedded template
// into ~/Library/LaunchAgents and loads it with launchctl bootstrap. The
// label is the module path in reverse-DNS order.
//
// launchd has no per-job time zone, so the configured time and days are moved
// to the system zone at install time; a DST change between the two zones
// moves the run until the next install. launchd starts a run missed while the
// machine was asleep when it wakes, and the daily run catches up on any days
// it still missed. Its output goes to daily.log and daily.err.log in the
// state directory.
//
// [Bot] keeps devtrack bot running with the agent
// com.github.flockyn.devtrack.bot, which launchd starts at login and again
// whenever the bot exits (KeepAlive). Its output goes to bot.log and
// bot.err.log in the state directory.
package launchd
