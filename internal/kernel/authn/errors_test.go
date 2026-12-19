package authn

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSuspendedError_MessageNamesTheContact(t *testing.T) {
	assert.Equal(t, "This account is suspended. Contact help@example.com.", (&SuspendedError{Contact: "help@example.com"}).ToAppError().Message())
	assert.Equal(t, "This account is suspended.", (&SuspendedError{}).ToAppError().Message())
}
