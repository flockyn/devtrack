// Package host defines the code host plugin: the [Host] interface and the
// [Change] it reports for each merge or pull request. Host plugins register
// a factory under [github.com/flockyn/devtrack/internal/config.KindHost]
// with plugin.Register and are built from [[hosts]] sections.
package host
