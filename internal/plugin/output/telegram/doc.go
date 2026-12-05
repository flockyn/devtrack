// Package telegram is the output plugin that sends the report to a Telegram
// chat through the Bot API.
//
// An [[outputs]] section with type telegram gives the bot's token and the
// chat_id to send to, and optionally a base_url for the Bot API
// (https://api.telegram.org when empty). Publish sends the day's section as
// plain text, and nothing when the run made no report. Text longer than
// Telegram's 4096-character limit is split into several messages between
// lines, and within a line only when the line alone is too long. Alert sends
// the error of a failed or partly failed run.
//
// The output is also an output.Asker. KeepWaiting sends the question about an
// unreachable VPN host with Keep waiting and Skip buttons, then long-polls
// getUpdates for a press on that message until the context's deadline, and
// answers the press. Each call gives up after 10 seconds, besides a long
// poll's wait. Errors never show the token, which is part of each
// request's URL.
package telegram
