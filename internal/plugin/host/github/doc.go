// Package github is the code host plugin for github.com and GitHub
// Enterprise Server, through its REST API.
//
// A [[hosts]] section of type github gives a token, sent as a Bearer token,
// and for GitHub Enterprise Server its base URL; the API is then under
// /api/v3. Without a url the host is github.com and its API api.github.com.
//
// A branch's repository is the owner/repo path of the remote it was pushed
// to, SSH or HTTPS; remotes on other hosts are skipped. For each branch the
// plugin lists the pull requests whose head is owner:branch, most recently
// updated first, following the Link header until one was last updated before
// the day. A pull request is open, closed, or merged when it has merged_at,
// and its project is the name of its base repository.
// Its check status combines the commit statuses and check runs of its head
// commit: failure if any failed, else pending if any is unfinished, else
// success; empty when there are none.
//
// Mine reads the token's user from /user, then asks the issue search for
// pull requests the user wrote that were created within the day, that
// involve them and were closed or merged within it, and that they reviewed,
// updated within it. It keeps the ones the user opened, merged (merged_by) or
// closed (the issue's closed_by) within the day, and those they submitted a
// review of within it, approving or not, with an approval kept for one they
// merged. Its remote is its base repository's web URL with ".git"; the
// search covers the day in its zone.
//
// Requests time out after 30 seconds. A 429, or a 403 with Retry-After or no
// requests remaining, is retried once after its Retry-After wait, when that
// is at most a minute; otherwise it is an error. With ssl_verify = false the
// server's certificate is not checked; the token is then sent to whoever answers.
package github
