package collector

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedactorMasksEveryPattern(t *testing.T) {
	r, err := NewRedactor([]string{`(?i)customer-\d+`, `secret`})
	require.NoError(t, err)
	assert.Equal(t, "Call [REDACTED] and [REDACTED] about [REDACTED]",
		r.Redact("Call Customer-42 and customer-7 about secret"))
	assert.Equal(t, "nothing here", r.Redact("nothing here"))
}

func TestRedactorReplacesLiterally(t *testing.T) {
	r, err := NewRedactor([]string{`(a)`})
	require.NoError(t, err)
	assert.Equal(t, "[REDACTED]b", r.Redact("ab"))
}

func TestNilRedactorKeepsText(t *testing.T) {
	var r *Redactor
	assert.Equal(t, "customer-42", r.Redact("customer-42"))

	empty, err := NewRedactor(nil)
	require.NoError(t, err)
	assert.Equal(t, "customer-42", empty.Redact("customer-42"))
}

func TestNewRedactorRejectsInvalidPattern(t *testing.T) {
	_, err := NewRedactor([]string{`(`})
	assert.ErrorContains(t, err, `redaction pattern "("`)
}
