package mcpserver_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/oauthgrant"
)

type grantsFake struct {
	token    string
	err      error
	asked    []oauthgrant.Target
	resource []string
	revoked  []oauthgrant.Reason
	deleted  []oauthgrant.Target
}

func (g *grantsFake) AccessToken(_ context.Context, t oauthgrant.Target, resource string) (string, error) {
	g.asked = append(g.asked, t)
	g.resource = append(g.resource, resource)
	return g.token, g.err
}

func (g *grantsFake) Revoke(_ context.Context, _ oauthgrant.Target, r oauthgrant.Reason) error {
	g.revoked = append(g.revoked, r)
	return nil
}

func (g *grantsFake) Delete(_ context.Context, t oauthgrant.Target) error {
	g.deleted = append(g.deleted, t)
	return nil
}

func (f *fixture) connect(t *testing.T, g mcpserver.Grants) *mcpserver.Server {
	t.Helper()
	f.svc.WithGrants(g)
	s, err := f.svc.ConnectCatalog(f.ctx, uuid.New(), mcpserver.CatalogInput{CatalogID: "yasaku", Name: "yasaku", URL: "https://yasaku.example.com/mcp"})
	require.NoError(t, err)
	return s
}

func TestService_ConnectCatalogCreatesThenRepoints(t *testing.T) {
	f := newFixture(t)
	g := &grantsFake{}
	f.svc.WithGrants(g)
	projectID := uuid.New()
	in := mcpserver.CatalogInput{CatalogID: "yasaku", Name: "yasaku", URL: "https://yasaku.example.com/mcp"}
	first, err := f.svc.ConnectCatalog(f.ctx, projectID, in)
	require.NoError(t, err)
	assert.Equal(t, mcpserver.AuthOAuth, first.AuthKind)
	assert.Equal(t, "yasaku", first.CatalogID)

	in.URL = "https://yasaku.example.org/mcp"
	second, err := f.svc.ConnectCatalog(f.ctx, projectID, in)
	require.NoError(t, err)
	assert.Equal(t, first.ID, second.ID, "a reconnect repoints the one server")
	assert.Equal(t, in.URL, f.store.Servers[first.ID].URL)
	assert.Len(t, f.store.Servers, 1)
}

func TestCredential_OAuthAsksTheGrant(t *testing.T) {
	f := newFixture(t)
	g := &grantsFake{token: "access-tok"}
	s := f.connect(t, g)

	srv, value, err := f.svc.Open(f.ctx, s.ID)
	require.NoError(t, err)
	assert.Equal(t, s.ID, srv.ID)
	assert.Equal(t, "access-tok", value)
	assert.Equal(t, []oauthgrant.Target{{Kind: oauthgrant.TargetMCPServer, ID: s.ID}}, g.asked)
	assert.Equal(t, []string{s.URL}, g.resource)
}

func TestCredential_OAuthReconnectNeeded(t *testing.T) {
	f := newFixture(t)
	cause := &oauthgrant.ReconnectNeededError{Reason: oauthgrant.ReasonInvalidGrant}
	s := f.connect(t, &grantsFake{err: cause})

	_, _, err := f.svc.Open(f.ctx, s.ID)
	e, ok := errors.AsType[*mcpserver.ReconnectNeededError](err)
	require.True(t, ok, "%T: %v", err, err)
	assert.Equal(t, "invalid_grant", e.Reason)
	assert.Equal(t, apperror.CodeMcpServerReconnectNeeded, codeOf(t, err))
	assert.Equal(t, "invalid_grant", reasonOf(t, err))

	nogrants := newFixture(t)
	s = nogrants.connect(t, &grantsFake{})
	bare := mcpserver.NewService(nogrants.store, nogrants.tx, testUnexpected())
	_, _, err = bare.Open(nogrants.ctx, s.ID)
	assert.Equal(t, "issuer_changed", reasonOf(t, err), "no grant service: the server needs a reconnect")
}

func TestCredential_TransientRefreshIsTokenUnavailable(t *testing.T) {
	for _, cause := range []error{errors.New("othra down"), &oauthgrant.BusyError{}} {
		f := newFixture(t)
		s := f.connect(t, &grantsFake{err: cause})
		_, _, err := f.svc.Open(f.ctx, s.ID)
		e, ok := errors.AsType[*mcpserver.TokenUnavailableError](err)
		require.True(t, ok, "%T: %v", err, err)
		assert.ErrorIs(t, e.Cause, cause)
		assert.Equal(t, apperror.CodeMcpServerTokenUnavailable, codeOf(t, err))
	}
}

func TestUpdate_OAuthURLChangeRevokesGrant(t *testing.T) {
	f := newFixture(t)
	g := &grantsFake{}
	s := f.connect(t, g)

	in := mcpserver.Input{Name: s.Name, URL: "https://yasaku.example.org/mcp", AuthKind: mcpserver.AuthOAuth}
	_, err := f.svc.Update(f.ctx, s.ID, in, nil)
	require.NoError(t, err)
	assert.Equal(t, []oauthgrant.Reason{oauthgrant.ReasonURLChanged}, g.revoked)

	in.TimeoutMS = 7000
	_, err = f.svc.Update(f.ctx, s.ID, in, nil)
	require.NoError(t, err)
	assert.Len(t, g.revoked, 1, "an edit that keeps the URL keeps the grant")
}

func TestUpdate_OAuthRefusesAValue(t *testing.T) {
	f := newFixture(t)
	s := f.connect(t, &grantsFake{})
	v := "x"
	_, err := f.svc.Update(f.ctx, s.ID, mcpserver.Input{Name: s.Name, URL: s.URL, AuthKind: mcpserver.AuthOAuth}, &v)
	assert.Equal(t, apperror.CodeMcpServerSecretRequired, codeOf(t, err))
	assert.Equal(t, "oauth_connect", reasonOf(t, err))
}

func TestUpdate_OAuthToKeyDeletesGrant(t *testing.T) {
	f := newFixture(t)
	g := &grantsFake{}
	s := f.connect(t, g)

	v := authValue
	got, err := f.svc.Update(f.ctx, s.ID, input(mcpserver.AuthBearer), &v)
	require.NoError(t, err)
	assert.Equal(t, []oauthgrant.Target{{Kind: oauthgrant.TargetMCPServer, ID: s.ID}}, g.deleted)
	assert.Empty(t, got.CatalogID)
}

func TestUpdate_SwitchToOAuthIsRefused(t *testing.T) {
	f := newFixture(t)
	s := f.create(t, mcpserver.AuthBearer)
	_, err := f.svc.Update(f.ctx, s.ID, input(mcpserver.AuthOAuth), nil)
	assert.Equal(t, "oauth_connect", reasonOf(t, err))
	_, err = f.svc.Create(f.ctx, uuid.New(), input(mcpserver.AuthOAuth), authValue)
	assert.Equal(t, "oauth_connect", reasonOf(t, err))
}

func TestDelete_OAuthDeletesGrant(t *testing.T) {
	f := newFixture(t)
	g := &grantsFake{}
	s := f.connect(t, g)
	require.NoError(t, f.svc.Delete(f.ctx, s.ID))
	assert.Equal(t, []oauthgrant.Target{{Kind: oauthgrant.TargetMCPServer, ID: s.ID}}, g.deleted)

	plain := newFixture(t)
	pg := &grantsFake{}
	plain.svc.WithGrants(pg)
	b := plain.create(t, mcpserver.AuthBearer)
	require.NoError(t, plain.svc.Delete(plain.ctx, b.ID))
	assert.Empty(t, pg.deleted, "a key server has no grant")
}

func TestListTools_OAuthSendsBearer(t *testing.T) {
	inner := mcpHandler(&mcp.Tool{Name: "t", InputSchema: objectSchema()})
	var seen []string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		inner.ServeHTTP(w, r)
	})
	p := newProbe(t, h, mcpserver.AuthNone, false, mcpserver.NewProbeClient(true))
	g := &grantsFake{token: "access-tok"}
	p.svc.WithGrants(g)
	oauth, err := p.svc.ConnectCatalog(p.ctx, uuid.New(), mcpserver.CatalogInput{CatalogID: "yasaku", Name: "oauth", URL: p.server.URL})
	require.NoError(t, err)

	_, err = p.svc.ListTools(p.ctx, oauth.ID)
	require.NoError(t, err)
	require.NotEmpty(t, seen)
	for _, v := range seen {
		assert.Equal(t, "Bearer access-tok", v)
	}
}
