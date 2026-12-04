package collector

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestScopeIdentityIgnoresCase(t *testing.T) {
	s := Scope{Identities: []string{"You@Example.com", "you@work.example.com"}}
	assert.True(t, s.Identity("you@example.com"))
	assert.True(t, s.Identity("YOU@WORK.EXAMPLE.COM"))
	assert.False(t, s.Identity("someone@example.com"))
	assert.False(t, s.Identity(""))
	assert.False(t, Scope{}.Identity("you@example.com"), "no identities records nothing")
}
