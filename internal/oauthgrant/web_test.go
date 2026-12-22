package oauthgrant

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/altalune-id/oauthrs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/web/layout"
)

func (e *env) callbackRequest(t *testing.T, principal *session.Principal, q url.Values) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	e.svc.Web(layout.Kit{}).Register(mux)
	req := httptest.NewRequest(http.MethodGet, CallbackPath+"?"+q.Encode(), nil)
	if principal != nil {
		ctx := session.SIDInto(session.PrincipalInto(req.Context(), *principal), testSID)
		req = req.WithContext(ctx)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func (e *env) person() *session.Principal {
	return &session.Principal{UserID: e.userID, Source: session.SourceOIDC, ActiveOrgID: e.orgID}
}

func TestWeb_CallbackRedirects(t *testing.T) {
	t.Run("a refusal goes back with its reason", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{})
		state := e.begin(t)
		e.prov.exchangeSet.RefreshToken = ""
		rec := e.callbackRequest(t, e.person(), e.callback(state))
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "/console/o/acme/projects/web/settings/integrations?connect=no_refresh_token", rec.Header().Get("Location"))
		assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	})
	t.Run("success keeps the return path query", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{})
		in := e.beginInput()
		in.ReturnPath = "/console/x?tab=a"
		u, err := e.svc.Begin(e.ctx(), in)
		require.NoError(t, err)
		parsed, err := url.Parse(u)
		require.NoError(t, err)
		rec := e.callbackRequest(t, e.person(), e.callback(parsed.Query().Get("state")))
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "/console/x?connect=ok&tab=a", rec.Header().Get("Location"))
	})
	t.Run("an unknown state goes to the console", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{})
		rec := e.callbackRequest(t, e.person(), e.callback("nope"))
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "/console/", rec.Header().Get("Location"))
	})
	t.Run("no session goes to login", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{})
		rec := e.callbackRequest(t, nil, e.callback("x"))
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "/login", rec.Header().Get("Location"))
		assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	})
	t.Run("a key credential goes to login", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{})
		p := e.person()
		p.Source = session.SourceAPIKey
		rec := e.callbackRequest(t, p, e.callback("x"))
		assert.Equal(t, "/login", rec.Header().Get("Location"))
	})
	t.Run("a person with no user id goes to login", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{})
		p := e.person()
		p.UserID = uuid.Nil
		rec := e.callbackRequest(t, p, e.callback("x"))
		assert.Equal(t, "/login", rec.Header().Get("Location"))
	})
	t.Run("an unexpected error is reported and fails the connect", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{})
		state := e.begin(t)
		e.finisher.err = assert.AnError
		reported := 0
		e.svc.unexpected = func(context.Context, string, error, ...any) *apperror.AppError {
			reported++
			return nil
		}
		rec := e.callbackRequest(t, e.person(), e.callback(state))
		assert.Equal(t, "/console/o/acme/projects/web/settings/integrations?connect=failed", rec.Header().Get("Location"))
		assert.Equal(t, 1, reported)
	})
}

func TestWeb_CallbackRefusesSupportSession(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	p := e.person()
	p.Support = &session.Support{}

	rec := e.callbackRequest(t, p, e.callback(state))

	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/login", rec.Header().Get("Location"))
	assert.Equal(t, 1, e.store.pendingCount(), "Complete never ran")
	assert.Zero(t, e.prov.exchangeCalls)
}
