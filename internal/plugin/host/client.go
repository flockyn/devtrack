package host

import (
	"crypto/tls"
	"net/http"
	"time"

	"github.com/flockyn/devtrack/internal/config"
)

// Unverified reports whether s sets ssl_verify = false; a missing key verifies.
func Unverified(s config.Section) bool {
	v, ok := s["ssl_verify"].(bool)
	return ok && !v
}

// Client returns an HTTP client with timeout that skips certificate
// verification only when s is [Unverified].
func Client(s config.Section, timeout time.Duration) *http.Client {
	c := &http.Client{Timeout: timeout}
	if Unverified(s) {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit opt-in per host
		c.Transport = t
	}
	return c
}
