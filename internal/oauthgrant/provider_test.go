package oauthgrant

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/altalune-id/oauthrs"
	"github.com/altalune-id/oidcrp/oidcrptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func discoveryServer(t *testing.T, status int, doc map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/.well-known/openid-configuration", r.URL.Path)
		w.WriteHeader(status)
		assert.NoError(t, json.NewEncoder(w).Encode(doc))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRPProvider_ScopesSupported(t *testing.T) {
	t.Run("lists the scopes", func(t *testing.T) {
		srv := discoveryServer(t, http.StatusOK, map[string]any{"scopes_supported": []string{"openid", "offline_access"}})
		p := &rpProvider{issuer: srv.URL + "/", http: srv.Client()}
		got, err := p.ScopesSupported(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []string{"openid", "offline_access"}, got)
	})
	t.Run("a document without the member is nil", func(t *testing.T) {
		srv := discoveryServer(t, http.StatusOK, map[string]any{"issuer": "x"})
		p := &rpProvider{issuer: srv.URL, http: srv.Client()}
		got, err := p.ScopesSupported(t.Context())
		require.NoError(t, err)
		assert.Nil(t, got)
	})
	t.Run("an error status fails", func(t *testing.T) {
		srv := discoveryServer(t, http.StatusInternalServerError, map[string]any{})
		p := &rpProvider{issuer: srv.URL, http: srv.Client()}
		_, err := p.ScopesSupported(t.Context())
		assert.Error(t, err)
	})
	t.Run("a document that is not JSON fails", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) }))
		t.Cleanup(srv.Close)
		p := &rpProvider{issuer: srv.URL, http: srv.Client()}
		_, err := p.ScopesSupported(t.Context())
		assert.Error(t, err)
	})
}

func TestBegin_AuthorizeURLCarriesPKCEResourceAndScope(t *testing.T) {
	idp := oidcrptest.New(t)
	prm := prmServer(t, oauthrs.ProtectedResource{AuthorizationServers: []string{idp.Issuer()}})
	cfg := realConfig(idp)
	cfg.ResourceClient = prm.Client()
	e := newEnv(t, oauthrs.ProtectedResource{})
	svc := NewService(e.store, fakeUOW{}, nil, cfg).WithSealer(e.sealer).WithAccess(e.access)
	in := e.beginInput()
	in.Resource = prm.URL + "/mcp"

	authURL, err := svc.Begin(e.ctx(), in)
	require.NoError(t, err)

	u, err := url.Parse(authURL)
	require.NoError(t, err)
	q := u.Query()
	assert.Equal(t, "S256", q.Get("code_challenge_method"))
	assert.NotEmpty(t, q.Get("code_challenge"))
	assert.Equal(t, in.Resource, q.Get("resource"))
	assert.True(t, strings.HasPrefix(q.Get("scope"), "openid "), q.Get("scope"))
	assert.Equal(t, "offline_access", strings.Fields(q.Get("scope"))[len(strings.Fields(q.Get("scope")))-1])
	assert.Equal(t, hash(q.Get("state")), pendingOf(t, e).StateHash)
	assert.Equal(t, cfg.ClientID, q.Get("client_id"))
}

func pendingOf(t *testing.T, e *env) *Pending {
	t.Helper()
	require.Equal(t, 1, e.store.pendingCount())
	for _, p := range e.store.pending {
		return p
	}
	return nil
}
