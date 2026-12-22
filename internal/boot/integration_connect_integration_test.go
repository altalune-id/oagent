//go:build integration

package boot

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/altalune-id/oauthrs"
	"github.com/altalune-id/oidcrp/oidcrptest"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/channel/openwa"
	"altalune.id/oagent/internal/kernel"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/pgtest"
)

type connectApp struct {
	idp        *oidcrptest.IDP
	resource   string
	svcs       *Services
	h          http.Handler
	orgID      uuid.UUID
	projectID  uuid.UUID
	projectPub string
}

const connectReturn = "/console/o/system/projects/default/settings/integrations"

func newConnectApp(t *testing.T) *connectApp {
	t.Helper()
	idp := oidcrptest.New(t)
	var resource string
	prm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(oauthrs.ProtectedResource{Resource: resource, AuthorizationServers: []string{idp.Issuer()}})
	}))
	t.Cleanup(prm.Close)
	resource = prm.URL + "/mcp"

	cfg := oidcConfig(idp)
	cfg.Auth.Genesis = config.GenesisConfig{Email: "root@example.com", Password: "genesis-password"}
	cfg.Integrations.Yasaku.URL = resource
	pool, _, schemaName := pgtest.MigratedRLS(t)
	cfg.Postgres.Schema = schemaName
	k := kernel.Kernel{Pool: pool, Reporter: apperror.NewReporter(nil, false)}
	svcs := buildServices(k, cfg)
	require.NoError(t, buildAuthSecrets(cfg, svcs, testLogger()))

	svcs.OAuthGrants = newOAuthGrants(k, cfg, svcs, idp.Client(), grantResourceClient(cfg))
	svcs.Integrations = buildIntegrations(cfg, svcs, db.NewTransactor(k.Pool), k.Reporter.Unexpected)
	wireGrants(svcs.OAuthGrants, svcs.MCPServers, svcs.Roles, svcs.Integrations, svcs.Channels, svcs.ChannelStore, openwa.New(true))
	svcs.Members.WithEffects(memberEffects(cfg, svcs))

	svcs.Caps.EnvGenesis = true
	require.NoError(t, firstBoot(t.Context(), cfg, svcs, testLogger(), false))
	svcs.OIDC = newOIDCProvider(cfg, idp.Client())
	h := buildHTTPHandler(httpSurfaces{
		api:    buildAPIHandler(svcs, nil, cfg.API, "", testLogger()),
		routes: buildRoutes(cfg, svcs, nil, nil), session: buildSessionMiddleware(cfg.HTTP.BasePath, svcs, nil),
	})

	sys, err := svcs.Orgs.System(t.Context())
	require.NoError(t, err)
	projects, err := svcs.Projects.List(t.Context(), sys.ID)
	require.NoError(t, err)
	require.NotEmpty(t, projects)
	return &connectApp{idp: idp, resource: resource, svcs: svcs, h: h, orgID: sys.ID, projectID: projects[0].ID, projectPub: projects[0].PublicID}
}

func (a *connectApp) signIn(t *testing.T, user oidcrptest.User, invite string) *http.Cookie {
	t.Helper()
	a.idp.User = user
	start := serve(a.h, httptest.NewRequest(http.MethodGet, "/login/oidc?return_to=/console/&invite="+invite, nil))
	require.Equal(t, http.StatusFound, start.Code, start.Body.String())
	q := a.idp.Authorize(start.Header().Get("Location"))
	rec := serve(a.h, httptest.NewRequest(http.MethodGet, "/oauth/callback?"+q.Encode(), nil), cookieNamed(start, "oagent_signin"))
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	sid := cookieNamed(rec, session.CookieName)
	require.NotNil(t, sid)
	return sid
}

func (a *connectApp) connect(t *testing.T, sid *http.Cookie) {
	t.Helper()
	start := serve(a.h, formPost("/integrations/yasaku/connect", url.Values{"project_id": {a.projectPub}, "return_to": {connectReturn}}), sid)
	require.Equal(t, http.StatusSeeOther, start.Code, start.Body.String())
	location := start.Header().Get("Location")
	require.True(t, strings.HasPrefix(location, a.idp.Issuer()), location)
	q := a.idp.Authorize(location)
	done := serve(a.h, httptest.NewRequest(http.MethodGet, "/integrations/oauth/callback?"+q.Encode(), nil), sid)
	require.Equal(t, http.StatusSeeOther, done.Code, done.Body.String())
	assert.Equal(t, connectReturn+"?connect=ok", done.Header().Get("Location"))
}

func (a *connectApp) server(t *testing.T) *mcpserver.Server {
	t.Helper()
	list, err := a.svcs.MCPServers.List(tenant.Into(t.Context(), tenant.Context{OrgID: a.orgID}), a.projectID)
	require.NoError(t, err)
	for _, s := range list {
		if s.CatalogID == "yasaku" {
			return s
		}
	}
	require.FailNow(t, "no yasaku server")
	return nil
}

func (a *connectApp) open(t *testing.T) (runOpened, error) {
	t.Helper()
	srv := a.server(t)
	got, err := runServers{servers: a.svcs.MCPServers}.Open(tenant.Into(t.Context(), tenant.Context{OrgID: a.orgID}), srv.ID)
	return runOpened{kind: got.AuthKind, value: got.AuthValue}, err
}

type runOpened struct{ kind, value string }

func (a *connectApp) revokesQueued(t *testing.T) int {
	t.Helper()
	list, err := a.svcs.Outbox.ListByTarget(tenant.Into(t.Context(), tenant.Context{OrgID: a.orgID}), oauthgrant.RevokeTarget, 50)
	require.NoError(t, err)
	return len(list)
}

func requireReconnect(t *testing.T, err error, reason string) {
	t.Helper()
	re, ok := apperror.AsAppError(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, apperror.CodeMcpServerReconnectNeeded, re.Code())
	assert.Equal(t, reason, re.Meta()["reason"])
}

func tokenAudience(t *testing.T, jwt string) []string {
	t.Helper()
	parts := strings.Split(jwt, ".")
	require.Len(t, parts, 3)
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		Aud json.RawMessage `json:"aud"`
	}
	require.NoError(t, json.Unmarshal(raw, &claims))
	var many []string
	if json.Unmarshal(claims.Aud, &many) == nil {
		return many
	}
	var one string
	require.NoError(t, json.Unmarshal(claims.Aud, &one))
	return []string{one}
}

func (a *connectApp) newMember(t *testing.T, email, sub string) (*http.Cookie, uuid.UUID) {
	t.Helper()
	c, err := a.svcs.Invites.Create(t.Context(), member.Requester{Operator: true}, a.orgID, email, member.RoleAdmin)
	require.NoError(t, err)
	sid := a.signIn(t, oidcrptest.User{Subject: sub, Email: email, EmailVerified: true, Name: sub}, c.Invite.PublicID)
	u, err := a.svcs.Users.ByEmail(t.Context(), email)
	require.NoError(t, err)
	return sid, u.ID
}

func TestIntegrationConnect_EndToEnd(t *testing.T) {
	t.Run("connect, then a removed member ends the grant and queues one revoke", func(t *testing.T) {
		a := newConnectApp(t)
		sid, bobID := a.newMember(t, "bob@example.com", "sub-bob")
		a.connect(t, sid)

		assert.Equal(t, a.resource, a.idp.Resources().Authorize)
		assert.Equal(t, a.resource, a.idp.Resources().Code)
		got, err := a.open(t)
		require.NoError(t, err)
		assert.Equal(t, "bearer", got.kind)
		require.NotEmpty(t, got.value)
		assert.Contains(t, tokenAudience(t, got.value), a.resource)

		root, err := a.svcs.Users.ByEmail(t.Context(), "root@example.com")
		require.NoError(t, err)
		require.NoError(t, a.svcs.Members.Remove(t.Context(), member.Requester{UserID: root.ID}, a.orgID, bobID))
		_, err = a.open(t)
		requireReconnect(t, err, "member_removed")
		assert.Equal(t, 1, a.revokesQueued(t))
	})

	t.Run("a URL change ends the grant", func(t *testing.T) {
		a := newConnectApp(t)
		a.connect(t, a.signIn(t, oidcrptest.User{Subject: "sub-root", Email: "root@example.com", EmailVerified: true, Name: "Root"}, ""))
		srv := a.server(t)
		ctx := tenant.Into(t.Context(), tenant.Context{OrgID: a.orgID})
		_, err := a.svcs.MCPServers.Update(ctx, srv.ID, mcpserver.Input{
			Name: srv.Name, URL: a.resource + "/v2", AuthKind: mcpserver.AuthOAuth, TimeoutMS: srv.TimeoutMS,
		}, nil)
		require.NoError(t, err)
		got, err := a.open(t)
		requireReconnect(t, err, "url_changed")
		assert.Empty(t, got.value)
	})

	t.Run("Disconnect ends the grant and keeps the server", func(t *testing.T) {
		a := newConnectApp(t)
		sid := a.signIn(t, oidcrptest.User{Subject: "sub-root", Email: "root@example.com", EmailVerified: true, Name: "Root"}, "")
		a.connect(t, sid)

		req := httptestJSON("/api/integration.v1.IntegrationService/DisconnectIntegration", `{"projectId":"`+a.projectPub+`","catalogId":"yasaku"}`)
		rec := serve(a.h, req, sid)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "INTEGRATION_STATUS_NOT_CONNECTED")

		got, err := a.open(t)
		requireReconnect(t, err, "disconnected")
		assert.Empty(t, got.value)
		assert.Equal(t, 1, a.revokesQueued(t))
	})
}

func httptestJSON(path, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}
