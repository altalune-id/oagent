package enduser_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"altalune.id/oagent/internal/enduser"
)

func TestValidClaimedID(t *testing.T) {
	for id, want := range map[string]bool{
		"alice": true, "u:42@site.example": true, strings.Repeat("a", 128): true,
		"": false, strings.Repeat("a", 129): false, "a b": false,
		"person:alice": false, "PERSON:alice": false, "key:abc": false,
	} {
		assert.Equal(t, want, enduser.ValidClaimedID(id), "%q", id)
	}
}
