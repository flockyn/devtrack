// Package telegram is the output plugin that sends the report to a Telegram
// chat through the Bot API.
//
// An [[outputs]] section with type telegram gives the bot's token and the
// chat_id to send to, and optionally a base_url for the Bot API
// (https://api.telegram.org when empty). Publish sends the day's section as
// plain text, split into several messages when it is longer than Telegram
// allows, and nothing when the run made no report. Alert sends the error of a
// failed or partly failed run. Archive sends a one-line summary of a year's
// archive: the year, how many files and the zip's path in the log repo.
//
// The output is also an output.Asker. KeepWaiting sends the question about an
// unreachable VPN host with Keep waiting and Skip buttons, then waits for a
// press on that message until the context's deadline. Telegram gives updates
// to one reader only, so while a bot runs (devtrack bot) the bot reads them
// and hands the press on; else KeepWaiting long-polls getUpdates itself and
// answers the press. The [botapi] client makes the calls.
package telegram
