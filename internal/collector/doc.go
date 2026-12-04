// Package collector turns Git hook invocations and manual entries into events.
//
// # Hooks
//
// [Capturer.Capture] records five hooks:
//
//   - post-commit: a commit with HEAD's SHA, subject, author and commit time
//   - post-checkout: a checkout of the new HEAD, for branch switches only (the
//     third argument is 1 and the previous HEAD is not null, as after a clone)
//   - post-merge: a merge with HEAD's SHA and subject
//   - post-rewrite: a rewrite with HEAD's SHA and subject, and "amend" or
//     "rebase" as text
//   - pre-push: a push per ref on standard input, deletions left out, with the
//     local SHA and branch, the remote ref and the pushed-to URL
//
// While a rebase is in progress it records no commit or checkout, as the
// rebase's rewrite describes them. A rebase is in progress when HEAD is
// detached and Git keeps a rebase-merge or rebase-apply folder, or HEAD's last
// reflog entry is a rebase's first checkout, which the apply backend makes
// before writing its folder. Only a detached HEAD costs the extra git call.
//
// It checks the cheapest things first, so an untracked run costs little:
// the hook and its arguments, then the [Scope], then the identity: the
// commit's author for post-commit, else the author Git would record now
// (git var GIT_AUTHOR_IDENT). Everything else comes from at most four git
// calls, with no network. Events name the repository by its alias or folder
// name and carry the origin URL (for pre-push, the pushed-to URL) without
// credentials; [Redactor] masks the subject, the branch and the ref.
//
// A repository is in scope when it is under a root and matches no exclude
// pattern. Exclude patterns are globs in which "**" matches any number of
// folders; a pattern matching a parent folder excludes everything below it.
// Paths are compared after expanding "~" and resolving symlinks, ignoring
// case where the file system does.
//
// # Manual entries
//
// Every way of adding a manual entry (command-line text, the editor and
// piped lines) goes through [ParseEntry], one line per entry:
//
//	@ Sprint planning 10:00-11:00 #shop
//
// A leading "@" makes a meeting, "!" a blocker and ">" a next step; plain
// text is work. Trailing tokens, in any order, set the time range
// ("HH:MM-HH:MM", start before end) and the project ("#name"). A "#" token
// of digits only, such as "#123", is an issue reference and stays in the
// text.
//
// When redaction is enabled, a [Redactor] masks the configured patterns in
// the text before the note is stored.
package collector
