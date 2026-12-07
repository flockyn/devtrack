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
// Requests time out after 30 seconds. A 429 response is retried once after
// its Retry-After wait, when that is at most a minute; otherwise it is an
// error. With ssl_verify = false the server's certificate is not checked; the
// token is then sent to whoever answers.
package gitlab
