package github

import (
	"net/url"
	"strings"
)

// repoPath returns the owner/repo path that remote points to on the GitHub
// at base; false when it is on another host.
func repoPath(base *url.URL, remote string) (string, bool) {
	host, path := splitRemote(remote)
	if host == "" || !strings.EqualFold(host, base.Hostname()) {
		return "", false
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	owner, repo, ok := strings.Cut(path, "/")
	if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") {
		return "", false
	}
	return path, true
}

// splitRemote returns the host and path of a URL or scp-style remote.
func splitRemote(remote string) (host, path string) {
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return "", ""
		}
		return u.Hostname(), u.Path
	}
	userHost, path, ok := strings.Cut(remote, ":")
	if !ok {
		return "", ""
	}
	return userHost[strings.LastIndex(userHost, "@")+1:], path
}

// Owns reports whether remote points to a repository on this GitHub.
func (h *Host) Owns(remote string) bool {
	_, ok := repoPath(h.base, remote)
	return ok
}
