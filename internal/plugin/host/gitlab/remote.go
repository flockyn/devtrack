package gitlab

import (
	"net/url"
	"strings"
)

// projectPath returns the path of the project, such as group/sub/app, that
// remote points to on the GitLab at base; false when it is on another host.
func projectPath(base *url.URL, remote string) (string, bool) {
	host, path, web := splitRemote(remote)
	if host == "" || !strings.EqualFold(host, base.Hostname()) {
		return "", false
	}
	path = strings.Trim(path, "/")
	if prefix := strings.Trim(base.Path, "/"); web && prefix != "" {
		path = strings.TrimPrefix(path, prefix+"/")
	}
	path = strings.TrimSuffix(path, ".git")
	return path, path != ""
}

// splitRemote returns the host and path of a URL or scp-style remote, and
// whether it is an http or https URL.
func splitRemote(remote string) (host, path string, web bool) {
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return "", "", false
		}
		return u.Hostname(), u.Path, u.Scheme == "http" || u.Scheme == "https"
	}
	userHost, path, ok := strings.Cut(remote, ":")
	if !ok {
		return "", "", false
	}
	return userHost[strings.LastIndex(userHost, "@")+1:], path, false
}

// Owns reports whether remote points to a project on this GitLab.
func (h *Host) Owns(remote string) bool {
	_, ok := projectPath(h.base, remote)
	return ok
}
