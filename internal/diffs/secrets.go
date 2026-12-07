package diffs

import (
	"net/netip"
	"regexp"
	"strings"
)

// Redacted replaces each secret the filter finds.
const Redacted = "«redacted»"

// SkipSecret is why a file keeps no lines in strict mode: it held a secret.
const SkipSecret = "secret"

// secret is a pattern of the secret filter. Group 1, when the pattern has
// it, is kept before the mask, and group 2 after it; keep, when set, tells
// a match that is no secret.
type secret struct {
	re   *regexp.Regexp
	keep func(line string, m []int) bool
}

var secrets = []secret{
	// Tokens and keys of common providers, JWTs and private key blocks.
	{re: regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{re: regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{30,}\b`)},
	{re: regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{22,}\b`)},
	{re: regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`)},
	{re: regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`)},
	{re: regexp.MustCompile(`\b[rsp]k_(?:live|test)_[A-Za-z0-9]{16,}\b`)},
	{re: regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`)},
	{re: regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{20,}`)},
	{re: regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`)},
	{re: regexp.MustCompile(`\b\d{8,10}:AA[A-Za-z0-9_-]{33}\b`)},
	{re: regexp.MustCompile(`\bSG\.[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{43}\b`)},
	{re: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)},
	{re: regexp.MustCompile(`-----(?:BEGIN|END) [A-Z ]*PRIVATE KEY(?: BLOCK)?-----`)},
	// The user and password of a connection string.
	{re: regexp.MustCompile(`(?i)(\b[a-z][a-z0-9+.-]*://)[^\s/:@'"]*:[^\s/@'"]+(@)`)},
	// A user and password given to curl, and an Authorization header's.
	{re: regexp.MustCompile(`((?:^|\s)(?:-u|--user)[=\s]\s*["']?)[^\s"':]*:[^\s"']+()`)},
	{re: regexp.MustCompile(`(?i)(\b(?:Basic|Bearer)\s+)[A-Za-z0-9._~+/-]{6,}=*()`)},
	// A quoted value assigned to a name of a password, secret, token or key.
	{re: regexp.MustCompile(`(?i)(\b[\w.-]*(?:password|passwd|pwd|secret|token|api_?key|access_?key|auth_?key|credential)[\w.-]*["']?\s*(?::=|=>|=|:)\s*["'])[^"'\s]{3,}(["'])`)},
	// An unquoted value of such a name, as YAML, INI, properties files and
	// connection strings give it; a value going on into code is left alone.
	{re: regexp.MustCompile(`(?i)(\b[\w.-]*` + secretName + `[\w.-]*["']?[ \t]*[:=][ \t]*)` + unquotedValue + `([\s;,&"'` + "`" + `)\]}]|$)`), keep: onMatch(noValue)},
	// An unquoted value of such an environment variable.
	{re: regexp.MustCompile(`^(\s*(?:export\s+)?[A-Z0-9_]*(?:PASSWORD|PASSWD|SECRET|TOKEN|API_KEY|APIKEY|ACCESS_KEY|PRIVATE_KEY|CREDENTIALS?)[A-Z0-9_]*\s*=\s*)[^\s"'$]\S*()$`)},
	// Email addresses, phone numbers, IP addresses, and host names where a
	// host is expected, but for the example and local ones.
	{re: regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@(?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,}\b`), keep: onMatch(exampleEmail)},
	{re: regexp.MustCompile(`\+\d{1,3}[ .-]?\(?\d{1,4}\)?(?:[ .-]?\d{2,4}){2,4}\b`)},
	{re: regexp.MustCompile(`\(\d{3}\) ?\d{3}[ .-]\d{4}\b`)},
	{re: regexp.MustCompile(`\b\d{3}[.-]\d{3}[.-]\d{4}\b`)},
	{re: regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`), keep: versionOrExampleIP},
	{re: regexp.MustCompile(`\b(?:[0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}\b`), keep: onMatch(exampleIP)},
	{re: regexp.MustCompile(`(?i)(` + hostContext + `)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}\b()`), keep: exampleHostIn},
}

const (
	// secretName is part of a name that holds a secret, in any case.
	secretName = `(?:password|passwd|pwd|secret|token|api[_.-]?key|access[_.-]?key|auth[_.-]?key|private[_.-]?key|credential)`
	// unquotedValue is a value that is neither quoted, a reference nor code.
	unquotedValue = `[^\s"'` + "`" + `;,&=$({\[<)\]}][^\s"'` + "`" + `;,&()\[\]{}]*`
)

// noValue reports whether an unquoted secret assignment sets no value.
func noValue(match string) bool {
	v := strings.TrimRight(match, " \t;,&\"'`)]}")
	v = strings.ToLower(v[strings.LastIndexAny(v, ":= \t")+1:])
	switch v {
	case "null", "nil", "none", "true", "false", "undefined", "~":
		return true
	}
	return false
}

// maskSecrets returns line with each secret masked, and whether it found any.
func maskSecrets(line string) (string, bool) {
	found := false
	for _, s := range secrets {
		var b strings.Builder
		last := 0
		for _, m := range s.re.FindAllStringSubmatchIndex(line, -1) {
			if s.keep != nil && s.keep(line, m) {
				continue
			}
			found = true
			b.WriteString(line[last:m[0]])
			if len(m) >= 6 {
				b.WriteString(line[m[2]:m[3]] + Redacted + line[m[4]:m[5]])
			} else {
				b.WriteString(Redacted)
			}
			last = m[1]
		}
		if last > 0 {
			line = b.String() + line[last:]
		}
	}
	return line, found
}

// maskHunks returns hunks with their secrets masked, and whether it found
// any. The lines between a private key block's start and end are masked
// whole.
func maskHunks(hunks []string) ([]string, bool) {
	if len(hunks) == 0 {
		return nil, false
	}
	out := make([]string, len(hunks))
	found := false
	inKey := map[byte]bool{}
	for i, h := range hunks {
		if !changed(h) {
			inKey = map[byte]bool{}
			masked, f := maskSecrets(h)
			out[i], found = masked, found || f
			continue
		}
		side, text := h[0], h[1:]
		begin := strings.Contains(text, "-----BEGIN ") && strings.Contains(text, "PRIVATE KEY")
		end := strings.Contains(text, "-----END ") && strings.Contains(text, "PRIVATE KEY")
		if inKey[side] || begin {
			out[i], found = h[:1]+Redacted, true
			inKey[side] = !end
			continue
		}
		masked, f := maskSecrets(text)
		out[i], found = h[:1]+masked, found || f
	}
	return out, found
}

// hostContext is what comes before a host: a URL's scheme or user, or a
// key naming a host, such as "host:", "DB_HOST=" or a Host header.
const hostContext = `://|(?:»|[\w.%+-])@|\b[\w.-]*(?:host|hostname|server|domain|endpoint)["']?[ \t]*(?::=|=>|[:=])[ \t]*["']?`

var (
	afterHostContext = regexp.MustCompile(`(?i)(?:` + hostContext + `)$`)
	versionBefore    = regexp.MustCompile(`(?i)(?:v|==|[<>~!]=|\^|~>?|version.*)$`)
)

// onMatch makes a keep function of f, which is given the whole match.
func onMatch(f func(match string) bool) func(string, []int) bool {
	return func(line string, m []int) bool { return f(line[m[0]:m[1]]) }
}

// exampleHostIn reports whether the host a host pattern matched in line is
// an example one.
func exampleHostIn(line string, m []int) bool {
	return exampleHost(strings.ToLower(line[m[3]:m[4]]))
}

// versionOrExampleIP reports whether the IPv4 address matched in line is an
// example one, or a public one that reads as a version number: after "v",
// "==" or the word version, and not where a host is expected.
func versionOrExampleIP(line string, m []int) bool {
	s, before := line[m[0]:m[1]], line[:m[0]]
	if exampleIP(s) {
		return true
	}
	ip := netip.MustParseAddr(s)
	if ip.IsPrivate() || ip.IsLinkLocalUnicast() || sharedRange.Contains(ip) || afterHostContext.MatchString(before) {
		return false
	}
	return versionBefore.MatchString(before)
}

// sharedRange is the address space shared by carriers, often used inside.
var sharedRange = netip.MustParsePrefix("100.64.0.0/10")

// exampleEmail reports whether the address is at an example domain.
func exampleEmail(addr string) bool {
	_, domain, _ := strings.Cut(addr, "@")
	return exampleHost(strings.ToLower(domain))
}

// exampleHost reports whether host is an example domain, RFC 2606's.
func exampleHost(host string) bool {
	for _, d := range []string{"example.com", "example.net", "example.org"} {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// exampleIP reports whether s is no IP address, or one for documentation,
// a loopback or the unspecified address.
func exampleIP(s string) bool {
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return true
	}
	for _, p := range docPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return ip.IsLoopback() || ip.IsUnspecified()
}

// docPrefixes are the IP ranges reserved for documentation.
var docPrefixes = []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("2001:db8::/32"),
}
