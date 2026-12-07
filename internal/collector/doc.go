// Package collector turns Git hook invocations and manual entries into events.
//
// # Hooks
//
// [Capturer.Capture] records four hooks:
//
//   - post-commit: a commit with HEAD's SHA, subject, author and commit time
//   - post-merge: a merge with HEAD's SHA and subject
//   - post-rewrite: a rewrite with HEAD's SHA and subject, and "amend" or
//     "rebase" as text
//   - pre-push: a push per ref on standard input, deletions left out, with the
//     local SHA and branch, the remote ref and the pushed-to URL
//
// It records nothing for post-checkout: a branch switch is not work, and the
// other hooks record the branches worked on. Older versions recorded a
// checkout event, which readers still accept.
//
// While a rebase is in progress it records no commit, as the rebase's rewrite
// describes it. A rebase is in progress when HEAD is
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
// # Commit changes
//
// [Capturer.Diff] returns the record of the changes (see package diffs) of
// the commit Capture recorded, or of an amend's rewrite, in the
// repository's diff mode, with why that mode applied; nothing for a merge,
// a rebase or a repository whose mode is off. [Scope.DiffMode] picks the
// mode: the override with the longest folder pattern matching the
// repository, else the first override of its origin's host, compared
// without case and port, else diffs.mode. The capture costs one more git
// call. The [Redactor] masks the record's body, paths and lines.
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
