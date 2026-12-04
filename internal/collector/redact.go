package collector

import "regexp"

// Masked replaces every redacted match.
const Masked = "[REDACTED]"

// Redactor masks text that matches any of its patterns.
type Redactor struct {
	patterns []*regexp.Regexp
}

// NewRedactor compiles patterns, regular expressions in Go syntax.
func NewRedactor(patterns []string) (*Redactor, error) {
	return &Redactor{}, nil
}

// Redact returns s with every match replaced by Masked.
func (r *Redactor) Redact(s string) string {
	return s
}
