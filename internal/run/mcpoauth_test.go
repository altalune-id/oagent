package run_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/run"
)

func oauthOpenErrors() map[string]struct {
	err  error
	code apperror.Code
} {
	return map[string]struct {
		err  error
		code apperror.Code
	}{
		"reconnect needed":  {&mcpserver.ReconnectNeededError{Reason: "invalid_grant"}, apperror.CodeMcpServerReconnectNeeded},
		"token unavailable": {&mcpserver.TokenUnavailableError{Cause: errors.New("othra down")}, apperror.CodeMcpServerTokenUnavailable},
	}
}

func TestServerGone_ReconnectNeededIsNotGone(t *testing.T) {
	for name, c := range oauthOpenErrors() {
		t.Run(name, func(t *testing.T) {
			room := newRoom(t, "dm")
			room.a.Decide(room.parked.ID, "approved", "")
			room.f.servers.OpenErr = c.err
			r := room.f.execute(t)
			require.NotNil(t, r)
			assert.Equal(t, run.StatusFailed, r.Status, "the resume is not expired as if the server were gone")
			assert.Equal(t, string(c.code), r.ErrorCode)
		})
	}
}

func TestStart_ReconnectNeededFailsTheRun(t *testing.T) {
	f := newSvc(t)
	f.servers.OpenErr = oauthOpenErrors()["reconnect needed"].err
	f.say(t, "hello")
	r := f.execute(t)
	assert.Equal(t, run.StatusFailed, r.Status)
	assert.Equal(t, string(apperror.CodeMcpServerReconnectNeeded), r.ErrorCode)
	assert.Empty(t, f.rt.Requests, "no runtime call")
}

func TestStart_TokenUnavailableFailsTheRun(t *testing.T) {
	f := newSvc(t)
	f.servers.OpenErr = oauthOpenErrors()["token unavailable"].err
	f.say(t, "hello")
	r := f.execute(t)
	assert.Equal(t, run.StatusFailed, r.Status)
	assert.Equal(t, string(apperror.CodeMcpServerTokenUnavailable), r.ErrorCode)
	assert.Empty(t, f.rt.Requests, "no runtime call")
}
