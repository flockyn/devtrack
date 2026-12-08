// Package gitlab is the code host plugin for GitLab, self-hosted or
// gitlab.com, through its REST API v4.
//
// A [[hosts]] section of type gitlab gives the base URL and a token, sent as
// PRIVATE-TOKEN. A branch's project is the path of the remote it was pushed
// to, SSH or HTTPS, nested groups included; remotes on other hosts are
// skipped. For each branch the plugin lists the merge requests from it
// updated since the day, following X-Next-Page, and reads each one for its
// head pipeline status. A project with requests is read once for its name;
// when that read fails, its requests are kept without a name.
//
// Mine reads the token's user from /user, then lists the merge requests of
// all projects that the user wrote, merged (merge_user_id) or reviews, last
// updated within the day. It keeps the ones the user opened, merged or closed
// within the day, by created_at, merged_at with merge_user or merged_by, and
// closed_at with closed_by, and the reviewed ones where the user left a note,
// requested changes or approved within the day; an approval is kept for a
// request they merged too. Each is read again for its head pipeline; its
// remote is its project's web URL with ".git".
//
// Requests time out after 30 seconds. A 429 response is retried once after
// its Retry-After wait, when that is at most a minute; otherwise it is an
// error. With ssl_verify = false the server's certificate is not checked; the
// token is then sent to whoever answers.
package gitlab
