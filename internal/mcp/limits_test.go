package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/ratelimit/memory"
	rootmcp "altalune.id/oagent/mcp"
)

func TestAuthenticate_ThrottleLimitsThePrincipalAndNotesTheRefusal(t *testing.T) {
	var s seen
	h := guarded(t, AuthOptions{
		Chain:     authn.Chain{&chainStub{p: keyPrincipal()}},
		KeyPrefix: "oagent_",
		Throttle:  authn.Throttle{Limiter: memory.New(100), Rule: ratelimit.Rule{Name: "test-principal", Rate: 1, Per: time.Minute, Burst: 2}},
	}, &s)
	var failed func() bool
	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("Authorization", "Bearer "+goodKey)
		ctx, f := ratelimit.WithFailureNote(req.Context())
		failed = f
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	require.Equal(t, http.StatusOK, send().Code)
	require.Equal(t, http.StatusOK, send().Code)
	assert.False(t, failed(), "an admitted call notes nothing")

	s.called = false
	rec := send()
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
	var body rootmcp.ErrorPayload
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, string(apperror.CodeAuthRateLimited), body.Code)
	assert.False(t, s.called)
	assert.True(t, failed(), "a limited principal keeps its per-IP charge")
}

func slowHandler(wait time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(wait):
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
	})
}

func toolCall(name string) *http.Request {
	return httptest.NewRequest(http.MethodPost, "/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`"}}`))
}

func TestDeadline_CutsASlowRequestWith503(t *testing.T) {
	h := Deadline(30*time.Millisecond, "slow_tool")(slowHandler(time.Minute))
	start := time.Now()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, toolCall("org_list"))
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	var body rootmcp.ErrorPayload
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "DEADLINE_EXCEEDED", body.Code)
}

func TestDeadline_ExemptToolIsNotCut(t *testing.T) {
	h := Deadline(30*time.Millisecond, "slow_tool")(slowHandler(100 * time.Millisecond))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, toolCall("slow_tool"))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":1,"result":{}}`, rec.Body.String())
}

func TestDeadline_FastRequestPassesThrough(t *testing.T) {
	h := Deadline(time.Second)(slowHandler(0))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, toolCall("org_list"))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
}
