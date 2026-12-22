package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/integration"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/scope"
)

const listingURL = "https://yasaku.example.com/mcp"

type fakeServers struct {
	servers    []*mcpserver.Server
	connected  []mcpserver.CatalogInput
	connectErr error
	listErr    error
	next       *mcpserver.Server
}

func (f *fakeServers) List(context.Context, uuid.UUID) ([]*mcpserver.Server, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.servers, nil
}

func (f *fakeServers) ConnectCatalog(_ context.Context, _ uuid.UUID, in mcpserver.CatalogInput) (*mcpserver.Server, error) {
	f.connected = append(f.connected, in)
	return f.next, f.connectErr
}

type fakeGrants struct {
	views             map[uuid.UUID]*oauthgrant.View
	begun             []oauthgrant.BeginInput
	revoked           []oauthgrant.Target
	reasons           []oauthgrant.Reason
	onRev             func(t oauthgrant.Target)
	beginErr, findErr error
}

func (f *fakeGrants) Begin(_ context.Context, in oauthgrant.BeginInput) (string, error) {
	f.begun = append(f.begun, in)
	if f.beginErr != nil {
		return "", f.beginErr
	}
	return "https://idp.example.com/authorize", nil
}

func (f *fakeGrants) Find(_ context.Context, t oauthgrant.Target) (*oauthgrant.View, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	return f.views[t.ID], nil
}

func (f *fakeGrants) Revoke(_ context.Context, t oauthgrant.Target, r oauthgrant.Reason) error {
	f.revoked = append(f.revoked, t)
	f.reasons = append(f.reasons, r)
	if f.onRev != nil {
		f.onRev(t)
	}
	return nil
}

func yasakuServer(t *testing.T, projectID uuid.UUID, url string) *mcpserver.Server {
	t.Helper()
	s, err := mcpserver.NewCatalog(uuid.New(), projectID, mcpserver.CatalogInput{CatalogID: "yasaku", Name: "yasaku", URL: url}, time.Now())
	require.NoError(t, err)
	return s
}

func newService(servers *fakeServers, grants *fakeGrants, urls map[string]string) *integration.Service {
	return integration.NewService(integration.NewStaticCatalog(urls), servers, grants, fakes.Transactor{}, apperror.NewReporter(nil, false).Unexpected)
}

var yasakuURLs = map[string]string{"yasaku": listingURL}

func TestList_Statuses(t *testing.T) {
	project := uuid.New()
	cases := []struct {
		name       string
		server     func(t *testing.T) *mcpserver.Server
		view       *oauthgrant.View
		wantStatus integration.EntryStatus
		wantReason string
	}{
		{"no server", func(*testing.T) *mcpserver.Server { return nil }, nil, integration.StatusNotConnected, ""},
		{"no grant", func(t *testing.T) *mcpserver.Server { return yasakuServer(t, project, listingURL) }, nil, integration.StatusNotConnected, ""},
		{"disconnected", func(t *testing.T) *mcpserver.Server { return yasakuServer(t, project, listingURL) },
			&oauthgrant.View{Status: oauthgrant.StatusReconnectNeeded, LastError: oauthgrant.ReasonDisconnected}, integration.StatusNotConnected, ""},
		{"reconnect needed", func(t *testing.T) *mcpserver.Server { return yasakuServer(t, project, listingURL) },
			&oauthgrant.View{Status: oauthgrant.StatusReconnectNeeded, LastError: oauthgrant.ReasonInvalidGrant}, integration.StatusReconnectNeeded, "invalid_grant"},
		{"url changed", func(t *testing.T) *mcpserver.Server { return yasakuServer(t, project, "https://old.example.com/mcp") },
			&oauthgrant.View{Status: oauthgrant.StatusOK}, integration.StatusReconnectNeeded, "url_changed"},
		{"connected", func(t *testing.T) *mcpserver.Server { return yasakuServer(t, project, listingURL) },
			&oauthgrant.View{Status: oauthgrant.StatusOK}, integration.StatusConnected, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			servers, grants := &fakeServers{}, &fakeGrants{views: map[uuid.UUID]*oauthgrant.View{}}
			if srv := tc.server(t); srv != nil {
				servers.servers = []*mcpserver.Server{srv}
				if tc.view != nil {
					grants.views[srv.ID] = tc.view
				}
			}
			got, err := newService(servers, grants, yasakuURLs).List(t.Context(), project)
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, tc.wantStatus, got[0].Status)
			assert.Equal(t, tc.wantReason, got[0].Reason)
		})
	}
}

func TestStart_RefusesNameConflict(t *testing.T) {
	hand := &mcpserver.Server{ID: uuid.New(), Name: "yasaku", AuthKind: mcpserver.AuthBearer}
	grants := &fakeGrants{}
	svc := newService(&fakeServers{servers: []*mcpserver.Server{hand}}, grants, yasakuURLs)
	_, err := svc.Start(t.Context(), integration.StartInput{CatalogID: "yasaku", ReturnPath: "/console/x"})
	refused, ok := errorsAsRefused(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, oauthgrant.RefusedTargetConflict, refused.Reason)
	assert.Empty(t, grants.begun)
}

func TestStart_BeginsTheListing(t *testing.T) {
	grants := &fakeGrants{}
	svc := newService(&fakeServers{}, grants, yasakuURLs)
	org, project, user := uuid.New(), uuid.New(), uuid.New()
	u, err := svc.Start(t.Context(), integration.StartInput{
		OrgID: org, ProjectID: project, UserID: user, SessionID: "sid", LoginHint: "a@example.com", CatalogID: "yasaku", ReturnPath: "/console/x",
	})
	require.NoError(t, err)
	assert.Equal(t, "https://idp.example.com/authorize", u)
	require.Len(t, grants.begun, 1)
	got := grants.begun[0]
	assert.Equal(t, oauthgrant.PendingTarget{Kind: oauthgrant.TargetMCPServer, Ref: "yasaku"}, got.Target)
	assert.Equal(t, listingURL, got.Resource)
	assert.Equal(t, []string{"yasaku:read", "yasaku:write", "offline_access"}, got.Scopes)
	assert.Equal(t, scope.McpserverWrite, got.Permission)
	assert.Equal(t, "sid", got.SessionID)
	assert.Equal(t, "/console/x", got.ReturnPath)

	_, err = svc.Start(t.Context(), integration.StartInput{CatalogID: "nope"})
	assert.True(t, integration.IsNotFoundError(err))
}

func TestFinish_ConnectsTheServer(t *testing.T) {
	srv := yasakuServer(t, uuid.New(), listingURL)
	servers := &fakeServers{next: srv}
	svc := newService(servers, &fakeGrants{}, yasakuURLs)
	id, err := svc.Finish(t.Context(), oauthgrant.Connection{Target: oauthgrant.PendingTarget{Kind: oauthgrant.TargetMCPServer, Ref: "yasaku"}, Resource: listingURL})
	require.NoError(t, err)
	assert.Equal(t, srv.ID, id)
	assert.Equal(t, []mcpserver.CatalogInput{{CatalogID: "yasaku", Name: "yasaku", URL: listingURL}}, servers.connected)
}

func TestFinish_RefusesResourceMismatch(t *testing.T) {
	servers := &fakeServers{}
	svc := newService(servers, &fakeGrants{}, yasakuURLs)
	_, err := svc.Finish(t.Context(), oauthgrant.Connection{Target: oauthgrant.PendingTarget{Ref: "yasaku"}, Resource: "https://old.example.com/mcp"})
	refused, ok := errorsAsRefused(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, oauthgrant.RefusedResourceMismatch, refused.Reason)
	assert.Empty(t, servers.connected)
}

func TestFinish_MapsNameTakenAndUnknownListing(t *testing.T) {
	svc := newService(&fakeServers{connectErr: &mcpserver.AlreadyExistsError{Name: "yasaku"}}, &fakeGrants{}, yasakuURLs)
	_, err := svc.Finish(t.Context(), oauthgrant.Connection{Target: oauthgrant.PendingTarget{Ref: "yasaku"}, Resource: listingURL})
	refused, ok := errorsAsRefused(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, oauthgrant.RefusedTargetConflict, refused.Reason)

	_, err = svc.Finish(t.Context(), oauthgrant.Connection{Target: oauthgrant.PendingTarget{Ref: "gone"}, Resource: listingURL})
	refused, ok = errorsAsRefused(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, oauthgrant.RefusedFailed, refused.Reason)
}

func TestDisconnect_RevokesGrant(t *testing.T) {
	project := uuid.New()
	srv := yasakuServer(t, project, listingURL)
	servers := &fakeServers{servers: []*mcpserver.Server{srv}}
	grants := &fakeGrants{views: map[uuid.UUID]*oauthgrant.View{srv.ID: {Status: oauthgrant.StatusOK}}}
	grants.onRev = func(t oauthgrant.Target) {
		grants.views[t.ID] = &oauthgrant.View{Status: oauthgrant.StatusReconnectNeeded, LastError: oauthgrant.ReasonDisconnected}
	}
	svc := newService(servers, grants, yasakuURLs)

	got, err := svc.Disconnect(t.Context(), project, "yasaku")
	require.NoError(t, err)
	assert.Equal(t, []oauthgrant.Target{{Kind: oauthgrant.TargetMCPServer, ID: srv.ID}}, grants.revoked)
	assert.Equal(t, []oauthgrant.Reason{oauthgrant.ReasonDisconnected}, grants.reasons)
	assert.Equal(t, integration.StatusNotConnected, got.Status)
	assert.Same(t, srv, got.Server)

	_, err = svc.Disconnect(t.Context(), project, "nope")
	assert.True(t, integration.IsNotFoundError(err))

	_, err = newService(&fakeServers{}, grants, yasakuURLs).Disconnect(t.Context(), project, "yasaku")
	assert.True(t, mcpserver.IsNotFoundError(err), "got %v", err)
}

func TestService_UnexpectedErrorsAreReportedExpectedPass(t *testing.T) {
	project := uuid.New()
	boom := errors.New("db down")
	var reported []string
	unexpected := func(_ context.Context, msg string, err error, _ ...any) *apperror.AppError {
		reported = append(reported, msg)
		return apperror.New(apperror.CodeIntegrationNotFound, msg).WithCause(err)
	}
	build := func(servers *fakeServers, grants *fakeGrants) *integration.Service {
		return integration.NewService(integration.NewStaticCatalog(yasakuURLs), servers, grants, fakes.Transactor{}, unexpected)
	}

	_, err := build(&fakeServers{listErr: boom}, &fakeGrants{}).List(t.Context(), project)
	require.ErrorIs(t, err, boom)
	assert.Equal(t, []string{"integration: list servers"}, reported)

	srv := yasakuServer(t, project, listingURL)
	_, err = build(&fakeServers{servers: []*mcpserver.Server{srv}}, &fakeGrants{findErr: boom}).List(t.Context(), project)
	require.ErrorIs(t, err, boom)
	assert.Equal(t, "integration: list", reported[1])

	_, err = build(&fakeServers{listErr: boom}, &fakeGrants{}).Disconnect(t.Context(), project, "yasaku")
	require.ErrorIs(t, err, boom)
	assert.Equal(t, "integration: disconnect", reported[2])

	n := len(reported)
	_, err = build(&fakeServers{}, &fakeGrants{}).Disconnect(t.Context(), project, "yasaku")
	assert.True(t, mcpserver.IsNotFoundError(err), "got %v", err)
	assert.Len(t, reported, n, "expected domain errors are not reported")
}

func TestService_StartAndFinishPassUnexpectedErrorsThrough(t *testing.T) {
	boom := errors.New("boom")
	_, err := newService(&fakeServers{listErr: boom}, &fakeGrants{}, yasakuURLs).Start(t.Context(), integration.StartInput{CatalogID: "yasaku"})
	require.ErrorIs(t, err, boom)

	_, err = newService(&fakeServers{}, &fakeGrants{beginErr: boom}, yasakuURLs).Start(t.Context(), integration.StartInput{CatalogID: "yasaku"})
	require.ErrorIs(t, err, boom)

	_, err = newService(&fakeServers{connectErr: boom}, &fakeGrants{}, yasakuURLs).Finish(t.Context(),
		oauthgrant.Connection{Target: oauthgrant.PendingTarget{Ref: "yasaku"}, Resource: listingURL})
	require.ErrorIs(t, err, boom)
	_, isRefusal := errorsAsRefused(err)
	assert.False(t, isRefusal)
}

func TestNotFoundError_MapsToItsCode(t *testing.T) {
	appErr := (&integration.NotFoundError{}).ToAppError()
	assert.Equal(t, apperror.CodeIntegrationNotFound, appErr.Code())
	assert.True(t, integration.IsExpectedError(&integration.NotFoundError{}))
	assert.False(t, integration.IsExpectedError(errors.New("boom")))
}
