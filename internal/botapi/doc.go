// Package botapi is a small client for the Telegram Bot API, shared by the
// telegram output and the bot.
//
// [New] takes the bot's token and the API's base URL
// (https://api.telegram.org when empty). [Client.Call] posts a method's
// parameters as JSON and returns its result, or an error with the API's
// description. Each call gives up after [Client.Timeout], besides a long
// poll's wait, and errors never show the token, which is part of each
// request's URL. [Client.Send] sends text in as many messages as Telegram's
// 4096-character limit needs, split between lines, and within a line only
// when the line alone is too long. [Client.Updates] long-polls getUpdates.
package botapi
