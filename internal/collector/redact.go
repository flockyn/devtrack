package collector

import (
	"fmt"
	"regexp"
)

// Masked replaces every redacted match.
const Masked = "[REDACTED]"

// Redactor masks text that matches any of its patterns.
type Redactor struct {
	patterns []*regexp.Regexp
}

// NewRedactor compiles patterns, regular expressions in Go syntax.
func NewRedactor(patterns []string) (*Redactor, error) {
	r := &Redactor{}
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("redaction pattern %q: %w", p, err)
		}
		r.patterns = append(r.patterns, re)
	}
	return r, nil
}

// Redact returns s with every match replaced by Masked. A nil Redactor
// returns s unchanged.
func (r *Redactor) Redact(s string) string {
	if r == nil {
		return s
	}
	for _, re := range r.patterns {
		s = re.ReplaceAllLiteralString(s, Masked)
	}
	return s
}
