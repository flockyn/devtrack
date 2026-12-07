// Package host defines the code host plugin: the [Host] interface and the
// [Change] it reports for each merge or pull request, with the branch it was
// looked up for. [Host.Mine] also finds the requests the token's user opened,
// merged, closed, reviewed or approved on a day, whatever the branch, each
// with the user's most significant role on it; [DayOf] gives the plugins the
// day's bounds in its location. Host plugins register
// a factory under [github.com/flockyn/devtrack/internal/config.KindHost]
// with plugin.Register and are built from [[hosts]] sections. [Client] makes
// their HTTP client, which skips certificate checks when ssl_verify = false.
package host
