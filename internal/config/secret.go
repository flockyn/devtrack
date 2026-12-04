package config

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// Mask replaces a secret in printed output.
const Mask = "********"

const envPrefix = "env:"

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Secret is a config value that is either the secret itself or an
// "env:NAME" reference to an environment variable that holds it.
type Secret string

// EnvName returns the variable name of an "env:NAME" reference.
func (s Secret) EnvName() (string, bool) {
	return strings.CutPrefix(string(s), envPrefix)
}

// Value returns the secret, reading a referenced variable through lookup.
// A reference to an unset or empty variable is an error.
func (s Secret) Value(lookup func(string) (string, bool)) (string, error) {
	name, ok := s.EnvName()
	if !ok {
		return string(s), nil
	}
	if v, set := lookup(name); set && v != "" {
		return v, nil
	}
	return "", fmt.Errorf("environment variable %s is not set", name)
}

// Resolve returns the secret, reading a referenced variable from the
// environment.
func (s Secret) Resolve() (string, error) {
	return s.Value(os.LookupEnv)
}

// Masked returns the secret safe to print: references stay as they are,
// anything else becomes Mask.
func (s Secret) Masked() Secret {
	if _, ok := s.EnvName(); ok || s == "" {
		return s
	}
	return Mask
}

// check reports a malformed reference.
func (s Secret) check() error {
	if name, ok := s.EnvName(); ok && !envName.MatchString(name) {
		return fmt.Errorf("%q is not a valid environment variable name", name)
	}
	return nil
}

// redactURL masks the password in a URL's user info, and the user name of an
// http or https URL without a password, as that is often a token. Other
// values, such as scp-style Git remotes, are returned unchanged.
func redactURL(s string) string {
	const placeholder = "REDACTED"
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return s
	}
	if _, ok := u.User.Password(); ok {
		u.User = url.UserPassword(u.User.Username(), placeholder)
	} else if u.Scheme == "https" || u.Scheme == "http" {
		u.User = url.User(placeholder)
	} else {
		return s
	}
	return strings.Replace(u.String(), placeholder+"@", Mask+"@", 1)
}
