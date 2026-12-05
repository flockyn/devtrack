// Package bot answers Telegram commands and buttons in local mode.
//
// [Bot.Run] long-polls getUpdates through the [botapi] client until its
// context is done, and answers only the configured chat. A message starting
// with the name of one of its [Command]s, such as "/add text", runs it with
// the rest of the message and replies with its text, "Nothing to show." when
// that is empty, or "Failed: " and its error; any other message gets the
// list of commands. Run returns the first error of the Bot API, so the
// service manager running the bot restarts it.
//
// Telegram gives updates to one reader only, so a running bot also takes the
// button presses on the daily run's VPN question: it writes each press to
// answers/<message id> in the state dir and answers it, and [WaitAnswer]
// reads it back there for the run that asked. A running bot holds bot.lock and
// bot.running in the state dir; a second bot fails with [ErrRunning], and
// [Running] probes bot.running to tell the daily run whether to wait for the
// bot instead of polling itself.
package bot
