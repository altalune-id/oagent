package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	integrationv1 "altalune.id/oagent/gen/go/integration/v1"
	"altalune.id/oagent/internal/integration"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/testutil/fakes"
)

type fakePeople struct {
	name string
	err  error
}

func (f fakePeople) Person(_ context.Context, id uuid.UUID) (publicID, name, email string, err error) {
	if f.err != nil {
		return "", "", "", f.err
	}
	return "usr-" + id.String()[:6], f.name, "ada@example.com", nil
}

type cpFixture struct {
	servers    *fakeServers
	grants     *fakeGrants
	cp         *integration.IntegrationService
	orgID      uuid.UUID
	projectID  uuid.UUID
	projectPub string
	server     *mcpserver.Server
	refs       *fakes.PublicIDs
}

func newCPFixture(t *testing.T) *cpFixture {
	t.Helper()
	refs := fakes.NewPublicIDs()
	f := &cpFixture{orgID: uuid.New(), projectID: uuid.New(), refs: refs}
	refs.Org(f.orgID)
	f.projectPub = refs.Project(f.projectID, f.orgID)
	f.server = yasakuServer(t, f.projectID, listingURL)
	f.server.AuthSealed = []byte("sealed-secret-bytes")
	f.servers = &fakeServers{servers: []*mcpserver.Server{f.server}}
	f.grants = &fakeGrants{views: map[uuid.UUID]*oauthgrant.View{f.server.ID: {
		Status: oauthgrant.StatusOK, Issuer: "https://othra.example.com/p/apps", Subject: "sub-1", Email: "ada@example.com",
		ConnectedBy: uuid.New(), CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}}}
	f.cp = integration.NewControlPlane(newService(f.servers, f.grants, yasakuURLs), refs, fakePeople{})
	return f
}

func (f *cpFixture) ctx() context.Context {
	return session.PrincipalInto(context.Background(), session.Principal{Source: session.SourceLocal, UserID: uuid.New(), ActiveOrgID: f.orgID})
}

func TestControlPlane_NeverReturnsTokens(t *testing.T) {
	f := newCPFixture(t)
	res, err := f.cp.ListIntegrations(f.ctx(), connect.NewRequest(&integrationv1.ListIntegrationsRequest{ProjectId: f.projectPub}))
	require.NoError(t, err)
	require.Len(t, res.Msg.GetIntegrations(), 1)
	got := res.Msg.GetIntegrations()[0]
	assert.Equal(t, integrationv1.IntegrationStatus_INTEGRATION_STATUS_CONNECTED, got.GetStatus())
	assert.Equal(t, "yasaku", got.GetCatalogId())
	assert.Equal(t, f.server.PublicID, got.GetMcpServerId())
	assert.Equal(t, "ada@example.com", got.GetAccount())
	assert.Equal(t, "othra.example.com", got.GetIssuerHost())
	assert.Equal(t, "ada@example.com", got.GetConnectedByName())
	assert.Equal(t, int64(1767323045), got.GetConnectedAt().GetSeconds())
	raw, err := protojson.Marshal(res.Msg)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "sealed-secret-bytes")
	assert.NotContains(t, string(raw), f.server.ID.String())
}

func TestControlPlane_DisconnectReturnsTheEntry(t *testing.T) {
	f := newCPFixture(t)
	f.grants.onRev = func(tg oauthgrant.Target) {
		f.grants.views[tg.ID] = &oauthgrant.View{Status: oauthgrant.StatusReconnectNeeded, LastError: oauthgrant.ReasonDisconnected}
	}
	res, err := f.cp.DisconnectIntegration(f.ctx(), connect.NewRequest(&integrationv1.DisconnectIntegrationRequest{ProjectId: f.projectPub, CatalogId: "yasaku"}))
	require.NoError(t, err)
	assert.Equal(t, integrationv1.IntegrationStatus_INTEGRATION_STATUS_NOT_CONNECTED, res.Msg.GetIntegration().GetStatus())
	assert.Empty(t, res.Msg.GetIntegration().GetAccount())
	assert.Nil(t, res.Msg.GetIntegration().GetConnectedAt())
}

func TestControlPlane_UnreachedProjectIsNotFound(t *testing.T) {
	f := newCPFixture(t)
	other := session.PrincipalInto(context.Background(), session.Principal{Source: session.SourceLocal, UserID: uuid.New(), ActiveOrgID: uuid.New()})
	for name, ctx := range map[string]context.Context{"other org": other, "no principal": context.Background()} {
		t.Run(name, func(t *testing.T) {
			_, err := f.cp.ListIntegrations(ctx, connect.NewRequest(&integrationv1.ListIntegrationsRequest{ProjectId: f.projectPub}))
			assert.True(t, integration.IsNotFoundError(err), "list: %v", err)
			_, err = f.cp.DisconnectIntegration(ctx, connect.NewRequest(&integrationv1.DisconnectIntegrationRequest{ProjectId: f.projectPub, CatalogId: "yasaku"}))
			assert.True(t, integration.IsNotFoundError(err), "disconnect: %v", err)
		})
	}
	_, err := f.cp.ListIntegrations(f.ctx(), connect.NewRequest(&integrationv1.ListIntegrationsRequest{ProjectId: "unknown"}))
	assert.True(t, integration.IsNotFoundError(err), "unknown project: %v", err)
	assert.Empty(t, f.grants.revoked)
}

func (f *cpFixture) withPeople(p fakePeople) *integration.IntegrationService {
	return integration.NewControlPlane(newService(f.servers, f.grants, yasakuURLs), f.refs, p)
}

func TestControlPlane_ReconnectNeededCarriesReason(t *testing.T) {
	f := newCPFixture(t)
	f.grants.views[f.server.ID] = &oauthgrant.View{
		Status: oauthgrant.StatusReconnectNeeded, LastError: oauthgrant.ReasonInvalidGrant, Subject: "sub-9",
		Issuer: "https://othra.example.com/p/apps", ConnectedBy: uuid.New(), CreatedAt: time.Now(),
	}
	res, err := f.cp.ListIntegrations(f.ctx(), connect.NewRequest(&integrationv1.ListIntegrationsRequest{ProjectId: f.projectPub}))
	require.NoError(t, err)
	got := res.Msg.GetIntegrations()[0]
	assert.Equal(t, integrationv1.IntegrationStatus_INTEGRATION_STATUS_RECONNECT_NEEDED, got.GetStatus())
	assert.Equal(t, string(oauthgrant.ReasonInvalidGrant), got.GetReason())
	assert.Equal(t, "sub-9", got.GetAccount(), "account falls back to the subject")
}

func TestControlPlane_ConnectedByShowsNameThenEmail(t *testing.T) {
	f := newCPFixture(t)
	cp := f.withPeople(fakePeople{name: "Ada Lovelace"})
	res, err := cp.ListIntegrations(f.ctx(), connect.NewRequest(&integrationv1.ListIntegrationsRequest{ProjectId: f.projectPub}))
	require.NoError(t, err)
	assert.Equal(t, "Ada Lovelace", res.Msg.GetIntegrations()[0].GetConnectedByName())
}

func TestControlPlane_PropagatesLookupFailures(t *testing.T) {
	boom := errors.New("boom")
	f := newCPFixture(t)
	req := connect.NewRequest(&integrationv1.ListIntegrationsRequest{ProjectId: f.projectPub})

	_, err := f.withPeople(fakePeople{err: boom}).ListIntegrations(f.ctx(), req)
	require.ErrorIs(t, err, boom)

	f.servers.listErr = boom
	_, err = f.cp.ListIntegrations(f.ctx(), req)
	require.Error(t, err)

	f = newCPFixture(t)
	_, err = f.withPeople(fakePeople{err: boom}).DisconnectIntegration(f.ctx(),
		connect.NewRequest(&integrationv1.DisconnectIntegrationRequest{ProjectId: f.projectPub, CatalogId: "yasaku"}))
	require.ErrorIs(t, err, boom)

	revoked := len(f.grants.revoked)
	_, err = f.cp.DisconnectIntegration(f.ctx(), connect.NewRequest(&integrationv1.DisconnectIntegrationRequest{ProjectId: f.projectPub, CatalogId: "nope"}))
	assert.True(t, integration.IsNotFoundError(err))
	assert.Len(t, f.grants.revoked, revoked)
}

func TestControlPlane_ScopedKeyListsButCannotDisconnect(t *testing.T) {
	f := newCPFixture(t)
	ctx := session.PrincipalInto(context.Background(), session.Principal{
		Source: session.SourceOIDC, UserID: uuid.New(), ActiveOrgID: f.orgID, ResourceIDs: []uuid.UUID{uuid.New()},
	})
	_, err := f.cp.ListIntegrations(ctx, connect.NewRequest(&integrationv1.ListIntegrationsRequest{ProjectId: f.projectPub}))
	require.NoError(t, err)
	_, err = f.cp.DisconnectIntegration(ctx, connect.NewRequest(&integrationv1.DisconnectIntegrationRequest{ProjectId: f.projectPub, CatalogId: "yasaku"}))
	assert.True(t, integration.IsNotFoundError(err), "got %v", err)
	assert.Empty(t, f.grants.revoked)
}
