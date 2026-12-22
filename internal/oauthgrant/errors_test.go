package oauthgrant

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestErrors_IsHelpers(t *testing.T) {
	cause := errors.New("boom")
	cases := []struct {
		name string
		err  error
		is   func(error) bool
	}{
		{"refused", &ConnectRefusedError{Reason: RefusedFailed, Cause: cause}, IsConnectRefusedError},
		{"reconnect", &ReconnectNeededError{Reason: ReasonInvalidGrant, Cause: cause}, IsReconnectNeededError},
		{"not found", &NotFoundError{}, IsNotFoundError},
		{"busy", &BusyError{Cause: cause}, IsBusyError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := fmt.Errorf("outer: %w", tc.err)
			assert.True(t, tc.is(wrapped))
			assert.True(t, IsExpectedError(wrapped))
			assert.False(t, tc.is(cause))
		})
	}
	assert.False(t, IsExpectedError(cause))
	assert.ErrorIs(t, &ConnectRefusedError{Reason: RefusedFailed, Cause: cause}, cause)
	assert.ErrorIs(t, &ReconnectNeededError{Reason: ReasonInvalidGrant, Cause: cause}, cause)
	assert.ErrorIs(t, &BusyError{Cause: cause}, cause)
}
