package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/ratelimit/memory"
	"altalune.id/oagent/internal/kernel/session"
)

func principalRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "test-principal", Rate: 1, Per: time.Minute, Burst: 2}
}

func TestThrottle_LimitsPerPrincipalAndNotesTheRefusal(t *testing.T) {
	th := Throttle{Limiter: memory.New(100), Rule: principalRule()}
	key := session.Principal{Source: session.SourceAPIKey, KeyID: uuid.New()}
	admit := func() (bool, error) {
		ctx, failed := ratelimit.WithFailureNote(t.Context())
		err := th.Admit(ctx, key)
		return failed(), err
	}

	failed, err := admit()
	require.NoError(t, err)
	assert.False(t, failed, "an admitted call notes nothing")
	require.NoError(t, th.Admit(t.Context(), key))
	failed, err = admit()
	le, ok := errors.AsType[*LimitedError](err)
	require.True(t, ok, "got %v", err)
	assert.Positive(t, le.RetryAfter)
	assert.True(t, failed, "a refused principal keeps its per-IP charge")
	ae := le.ToAppError()
	assert.Equal(t, apperror.CodeAuthRateLimited, ae.Code())
	assert.NotEmpty(t, ae.Meta()["retry_after"])

	other := session.Principal{Source: session.SourceLocal, UserID: uuid.New()}
	assert.NoError(t, th.Admit(t.Context(), other), "another principal has its own budget")
}

func TestThrottle_ZeroValueAdmitsEveryCall(t *testing.T) {
	for range 10 {
		ctx, failed := ratelimit.WithFailureNote(t.Context())
		require.NoError(t, Throttle{}.Admit(ctx, session.Principal{}))
		assert.False(t, failed())
	}
}

type brokenStore struct{}

func (brokenStore) Allow(context.Context, string, ratelimit.Rule) (ratelimit.Result, error) {
	return ratelimit.Result{}, errors.New("store down")
}
func (brokenStore) Reset(context.Context, string) error { return nil }

func TestThrottle_StoreDownIsUnavailable(t *testing.T) {
	ctx, failed := ratelimit.WithFailureNote(t.Context())
	err := Throttle{Limiter: brokenStore{}, Rule: principalRule()}.Admit(ctx, session.Principal{UserID: uuid.New()})
	assert.True(t, IsUnavailableError(err), "got %v", err)
	assert.True(t, failed(), "an uncounted call keeps its per-IP charge")
}

func TestInterceptor_AdmitsThroughTheThrottle(t *testing.T) {
	p := session.Principal{Source: session.SourceAPIKey, KeyID: uuid.New(), Scopes: []string{"agent:read"}}
	s := &seen{}
	srv := serve(t, InterceptorOptions{
		Chain:        Chain{&fakeAuthn{p: p}},
		KeyPrefix:    testPrefix,
		CookieSecret: testSecret,
		Permissions:  PermissionTable{procRead: {"agent:read"}},
		Throttle:     Throttle{Limiter: memory.New(100), Rule: principalRule()},
	}, s)
	require.NoError(t, call(t, srv, procRead, "Bearer oagent_x"))
	require.NoError(t, call(t, srv, procRead, "Bearer oagent_x"))
	s.called = false
	err := call(t, srv, procRead, "Bearer oagent_x")
	require.Error(t, err)
	assert.False(t, s.called, "a limited principal never reaches the handler")
	_, ok := errors.AsType[*LimitedError](s.err)
	assert.True(t, ok, "got %v", s.err)
	assert.NotEqual(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}
