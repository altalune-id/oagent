package ratelimit

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNoteFailedCredential(t *testing.T) {
	NoteFailedCredential(t.Context())

	ctx, failed := WithFailureNote(t.Context())
	assert.False(t, failed(), "a fresh note is clear")
	NoteFailedCredential(ctx)
	assert.True(t, failed())
}
