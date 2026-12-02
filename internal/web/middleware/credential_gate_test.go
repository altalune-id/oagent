package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/ratelimit/memory"
	"altalune.id/oagent/internal/kernel/session"
)

func gateRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "test-auth-fail-ip", Rate: 1, Per: time.Minute, Burst: 3}
}

type verifier struct{ calls int }

func (v *verifier) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	v.calls++
	if r.Header.Get("Authorization") == "Bearer good" {
		w.WriteHeader(http.StatusOK)
		return
	}
	ratelimit.NoteFailedCredential(r.Context())
	w.WriteHeader(http.StatusUnauthorized)
}

func gated(t *testing.T, l ratelimit.Refunder) (http.Handler, *verifier) {
	t.Helper()
	v := &verifier{}
	return CredentialGate{Limiter: l, Rule: gateRule(), Code: "AUT003"}.Wrap(v), v
}

func call(h http.Handler, ip, authorization string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/x", nil)
	r.RemoteAddr = ip + ":1234"
	if authorization != "" {
		r.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCredentialGate_ForgedFloodIsRefusedBeforeVerification(t *testing.T) {
	h, v := gated(t, memory.New(100))
	for range 3 {
		assert.Equal(t, http.StatusUnauthorized, call(h, "192.0.2.1", "Bearer forged").Code)
	}
	for range 20 {
		w := call(h, "192.0.2.1", "Bearer forged")
		require.Equal(t, http.StatusTooManyRequests, w.Code)
		assert.NotEmpty(t, w.Header().Get("Retry-After"))
		assert.Contains(t, w.Body.String(), `"code":"AUT003"`)
	}
	assert.Equal(t, 3, v.calls, "the verifier runs only within the burst")

	assert.Equal(t, http.StatusUnauthorized, call(h, "192.0.2.2", "Bearer forged").Code, "another IP has its own budget")
}

func TestCredentialGate_ValidCredentialSpendsNoBudget(t *testing.T) {
	h, v := gated(t, memory.New(100))
	for range 20 {
		require.Equal(t, http.StatusOK, call(h, "192.0.2.1", "Bearer good").Code)
	}
	for range 3 {
		assert.Equal(t, http.StatusUnauthorized, call(h, "192.0.2.1", "Bearer forged").Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, call(h, "192.0.2.1", "Bearer forged").Code)
	assert.Equal(t, 23, v.calls)
}

func TestCredentialGate_NoCredentialIsNotCharged(t *testing.T) {
	h, v := gated(t, memory.New(100))
	for range 10 {
		assert.Equal(t, http.StatusUnauthorized, call(h, "192.0.2.1", "").Code)
	}
	assert.Equal(t, 10, v.calls)
}

func TestCredentialGate_SessionCookieIsCharged(t *testing.T) {
	h, v := gated(t, memory.New(100))
	for range 5 {
		r := httptest.NewRequest(http.MethodPost, "/api/x", nil)
		r.RemoteAddr = "192.0.2.1:1"
		r.AddCookie(&http.Cookie{Name: session.CookieName, Value: "forged"})
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	assert.Equal(t, 3, v.calls)
}

type downStore struct{}

func (downStore) Allow(context.Context, string, ratelimit.Rule) (ratelimit.Result, error) {
	return ratelimit.Result{}, errors.New("store down")
}
func (downStore) Reset(context.Context, string) error                  { return nil }
func (downStore) Refund(context.Context, string, ratelimit.Rule) error { return nil }

func TestCredentialGate_StoreDownFailsClosed(t *testing.T) {
	h, v := gated(t, downStore{})
	assert.Equal(t, http.StatusServiceUnavailable, call(h, "192.0.2.1", "Bearer good").Code)
	assert.Zero(t, v.calls)
}

func TestCredentialGate_NilLimiterPassesThrough(t *testing.T) {
	v := &verifier{}
	h := CredentialGate{Rule: gateRule()}.Wrap(v)
	for range 10 {
		call(h, "192.0.2.1", "Bearer forged")
	}
	assert.Equal(t, 10, v.calls)
}

func TestCredentialGate_UnauthenticatedHandlerSpendsNothing(t *testing.T) {
	h := CredentialGate{Limiter: memory.New(100), Rule: gateRule(), Code: "AUT003"}.Wrap(http.NotFoundHandler())
	for range 20 {
		r := httptest.NewRequest(http.MethodGet, "/api/docs", nil)
		r.RemoteAddr = "192.0.2.1:1"
		r.AddCookie(&http.Cookie{Name: session.CookieName, Value: "signed-in"})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		require.Equal(t, http.StatusNotFound, w.Code)
	}
}

func TestCredentialGate_HangUpKeepsTheCharge(t *testing.T) {
	l := memory.New(100)
	ctx, cancel := context.WithCancel(t.Context())
	hungUp := CredentialGate{Limiter: l, Rule: gateRule(), Code: "AUT003"}.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { cancel() }))
	for range 3 {
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/x", nil)
		r.RemoteAddr = "192.0.2.1:1"
		r.Header.Set("Authorization", "Bearer good")
		hungUp.ServeHTTP(httptest.NewRecorder(), r)
	}
	h, _ := gated(t, l)
	assert.Equal(t, http.StatusTooManyRequests, call(h, "192.0.2.1", "Bearer good").Code)
}
