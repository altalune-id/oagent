package audit_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/audit"
)

func TestCursor_RoundTrips(t *testing.T) {
	c := audit.Cursor{At: time.Date(2026, 12, 1, 10, 0, 0, 123456000, time.UTC), PublicID: "e_1"}
	got, err := audit.ParseCursor(c.Token())
	require.NoError(t, err)
	assert.Equal(t, c, got)

	zero, err := audit.ParseCursor("")
	require.NoError(t, err)
	assert.Equal(t, audit.Cursor{}, zero)
	assert.Empty(t, audit.Cursor{}.Token())
}

func TestParseCursor_RefusesForgedTokens(t *testing.T) {
	for _, token := range []string{"!!", "bm90IGpzb24", "e30", "eyJhdCI6IjIwMjYtMTItMDFUMTA6MDA6MDBaIn0"} {
		_, err := audit.ParseCursor(token)
		bad, ok := errors.AsType[*audit.InvalidPageTokenError](err)
		require.True(t, ok, "%q: %v", token, err)
		assert.Equal(t, apperror.CodeValidation, bad.ToAppError().Code(), token)
	}
}

func TestNoUnitOfWorkError(t *testing.T) {
	assert.Contains(t, (&audit.NoUnitOfWorkError{Action: "org.updated"}).Error(), "org.updated")
}
