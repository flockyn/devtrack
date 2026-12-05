// Package scheduler defines how DevTrack registers "devtrack daily" with the
// operating system's scheduler: the [Scheduler] interface its backends
// implement, the [Schedule] they register and the [Runner] they use to call
// system commands such as systemctl or crontab. [Service] is the same for
// keeping "devtrack bot" running.
package scheduler
