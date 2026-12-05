// Package systemd schedules the daily run with a systemd user timer. It
// renders devtrack-daily.service and devtrack-daily.timer from embedded
// templates into the user unit directory, then enables the timer with
// systemctl --user. The timer is persistent, so a run missed while the
// machine was off or asleep starts as soon as it is back.
//
// [Service] keeps devtrack bot running with the user service
// devtrack-bot.service, which systemd restarts whenever the bot exits.
package systemd
