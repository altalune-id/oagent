//go:build integration

package boot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/altalune-id/oauthrs"
	"github.com/altalune-id/oidcrp/oidcrptest"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/channel/openwa"
	"altalune.id/oagent/internal/kernel"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/pgtest"
	"altalune.id/oagent/internal/webhook"
)

const (
	waOrg      = "7b2a4c1e-0000-4000-8000-000000000001"
	waProject  = "7b2a4c1e-0000-4000-8000-000000000002"
	waDevice   = "dev_V1StGXR8Z5jdHi6B"
	waDevice2  = "dev_B6iHdjZ5R8XGtS1V"
	waEndpoint = "7b2a4c1e-0000-4000-8000-0000000000e1"
	waReturn   = "/console/o/system/projects/default/agents/bot/channels/whatsapp"
)

type waCall struct {
	Proc        string
	Body        map[string]any
	Revocations int
}

type fakeGOpenWA struct {
	mu      sync.Mutex
	srv     *httptest.Server
	idp     *oidcrptest.IDP
	calls   []waCall
	created map[string]bool
	rotated int
}

func newFakeGOpenWA(t *testing.T, idp *oidcrptest.IDP) *fakeGOpenWA {
	t.Helper()
	f := &fakeGOpenWA{idp: idp, created: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/api", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(oauthrs.ProtectedResource{Resource: f.srv.URL + "/api", AuthorizationServers: []string{idp.Issuer()}})
	})
	mux.HandleFunc("POST /api/{proc...}", f.serve)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGOpenWA) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	proc := r.PathValue("proc")
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.calls = append(f.calls, waCall{Proc: proc, Body: body, Revocations: f.idp.Revocations()})
	w.Header().Set("Content-Type", "application/json")
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"unauthenticated"}`))
		return
	}
	reply := map[string]any{}
	switch proc {
	case "org.v1.OrgService/ListOrgs":
		reply = map[string]any{"orgs": []map[string]any{{"id": waOrg, "slug": "acme", "name": "Acme", "manager": true}}}
	case "project.v1.ProjectService/ListProjects":
		reply = map[string]any{"projects": []map[string]any{{"id": waProject, "slug": "main", "name": "Main"}}}
	case "device.v1.DeviceService/ListDevices":
		reply = map[string]any{"devices": []map[string]any{{"id": waDevice, "name": "Phone"}, {"id": waDevice2, "name": "Spare"}}}
	case "webhook.v1.WebhookService/CreateWebhook":
		key := body["deviceId"].(string) + body["url"].(string)
		if f.created[key] {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":"already_exists"}`))
			return
		}
		f.created[key] = true
		reply = map[string]any{"webhook": map[string]any{"id": waEndpoint}, "secret": "whsec_first"}
	case "webhook.v1.WebhookService/ListWebhooks":
		var hooks []map[string]any
		for _, c := range f.calls {
			if c.Proc == "webhook.v1.WebhookService/CreateWebhook" {
				hooks = append(hooks, map[string]any{"id": waEndpoint, "url": c.Body["url"], "deviceId": c.Body["deviceId"]})
				break
			}
		}
		reply = map[string]any{"webhooks": hooks}
	case "webhook.v1.WebhookService/RotateWebhookSecret":
		f.rotated++
		reply = map[string]any{"webhook": map[string]any{"id": waEndpoint}, "secret": "whsec_rotated_" + strconv.Itoa(f.rotated)}
	case "message.v1.MessageService/Send":
		reply = map[string]any{"message": map[string]any{"id": "msg_Out0xxxxxxxxxxxx"}}
	}
	_ = json.NewEncoder(w).Encode(reply)
}

func (f *fakeGOpenWA) procs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.calls))
	for i, c := range f.calls {
		out[i] = c.Proc
	}
	return out
}

func (f *fakeGOpenWA) count(proc string) int {
	n := 0
	for _, p := range f.procs() {
		if p == proc {
			n++
		}
	}
	return n
}

func (f *fakeGOpenWA) last(proc string) waCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range slices.Backward(f.calls) {
		if c.Proc == proc {
			return c
		}
	}
	return waCall{}
}

type openwaApp struct {
	*connectApp
	wa   *fakeGOpenWA
	conn *channel.Connection
}

func newOpenwaApp(t *testing.T) *openwaApp {
	t.Helper()
	idp := oidcrptest.New(t)
	wa := newFakeGOpenWA(t, idp)
	cfg := oidcConfig(idp)
	cfg.Auth.Genesis = config.GenesisConfig{Email: "root@example.com", Password: "genesis-password"}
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
	app := &connectApp{idp: idp, svcs: svcs, h: h, orgID: sys.ID, projectID: projects[0].ID, projectPub: projects[0].PublicID}

	in := tenant.Into(t.Context(), tenant.Context{OrgID: app.orgID, ProjectID: app.projectID})
	ag, err := svcs.Agents.Create(t.Context(), agent.CreateRequest{OrgID: app.orgID, ProjectID: app.projectID, Slug: "bot", Name: "Bot"})
	require.NoError(t, err)
	conn, err := svcs.Channels.CreateToken(in, app.projectID, ag.ID, channel.Input{BaseURL: wa.srv.URL})
	require.NoError(t, err)
	return &openwaApp{connectApp: app, wa: wa, conn: conn}
}

func (a *openwaApp) in(t *testing.T) context.Context {
	t.Helper()
	return tenant.Into(t.Context(), tenant.Context{OrgID: a.orgID, ProjectID: a.projectID})
}

func (a *openwaApp) signInRoot(t *testing.T) *http.Cookie {
	t.Helper()
	return a.signIn(t, oidcrptest.User{Subject: "sub-root", Email: "root@example.com", EmailVerified: true, Name: "Root"}, "")
}

func (a *openwaApp) signInBob(t *testing.T) (*http.Cookie, uuid.UUID) {
	t.Helper()
	return a.newMember(t, "bob@example.com", "sub-bob")
}

func (a *openwaApp) signInToGOpenWA(t *testing.T, sid *http.Cookie) {
	t.Helper()
	start := serve(a.h, formPost("/channels/"+a.conn.PublicID+"/connect", url.Values{"return_to": {waReturn}}), sid)
	require.Equal(t, http.StatusSeeOther, start.Code, start.Body.String())
	location := start.Header().Get("Location")
	require.True(t, strings.HasPrefix(location, a.idp.Issuer()), location)
	done := serve(a.h, httptest.NewRequest(http.MethodGet, "/integrations/oauth/callback?"+a.idp.Authorize(location).Encode(), nil), sid)
	require.Equal(t, http.StatusSeeOther, done.Code, done.Body.String())
	assert.Equal(t, waReturn+"?connect=ok", done.Header().Get("Location"))
}

func (a *openwaApp) rpc(t *testing.T, sid *http.Cookie, method, body string) string {
	t.Helper()
	rec := serve(a.h, httptestJSON("/api/channel.v1.ChannelService/"+method, body), sid)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return rec.Body.String()
}

func (a *openwaApp) bind(t *testing.T, sid *http.Cookie, device string) string {
	t.Helper()
	return a.rpc(t, sid, "BindConnection", `{"id":"`+a.conn.PublicID+`","openwaOrg":"`+waOrg+`","openwaProject":"`+waProject+`","deviceId":"`+device+`"}`)
}

func (a *openwaApp) drainOutbox(t *testing.T) {
	t.Helper()
	ctx := a.in(t)
	entries, err := a.svcs.Outbox.ListByTarget(ctx, oauthgrant.RevokeTarget, 50)
	require.NoError(t, err)
	for _, e := range entries {
		require.NoError(t, a.svcs.OAuthGrants.RevokeDeliverer().Deliver(ctx, e))
	}
}

func (a *openwaApp) signedDelivery(secret string) (*http.Request, []byte) {
	body := []byte(`{"type":"message.matched"}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	r := httptest.NewRequest(http.MethodPost, "/hooks/openwa/"+a.conn.PublicID, nil)
	r.Header.Set("X-Gopenwa-Timestamp", ts)
	r.Header.Set("X-Gopenwa-Signature", webhook.Sign(secret, ts, body))
	r.Header.Set("X-Gopenwa-Delivery-Id", "dlv_1")
	return r, body
}

func (a *openwaApp) verifies(t *testing.T, secret string) bool {
	t.Helper()
	ing := channel.NewIngest(channel.IngestParams{Service: a.svcs.Channels, Store: a.svcs.ChannelStore, Provider: a.svcs.ChannelProvider}).Binding()
	resolved, ok, err := ing.Resolver.Resolve(t.Context(), a.conn.PublicID)
	require.NoError(t, err)
	require.True(t, ok, "the connection resolves while its grant is ok")
	r, body := a.signedDelivery(secret)
	return ing.Verifier.Verify(r, body, resolved) == nil
}

func TestOpenwaConnect_EndToEnd(t *testing.T) {
	a := newOpenwaApp(t)
	sid := a.signInRoot(t)
	in := a.in(t)

	a.signInToGOpenWA(t, sid)
	assert.Equal(t, a.wa.srv.URL+"/api", a.idp.Resources().Authorize)
	orgs := a.rpc(t, sid, "ListOpenwaOrgs", `{"id":"`+a.conn.PublicID+`"}`)
	assert.Contains(t, orgs, waOrg)
	assert.Contains(t, orgs, `"manager":true`)

	out := a.bind(t, sid, waDevice)
	var bound struct {
		Connection struct {
			NeedsDevice bool   `json:"needsDevice"`
			DeviceID    string `json:"deviceId"`
		} `json:"connection"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &bound))
	assert.False(t, bound.Connection.NeedsDevice, "the row left setup")
	assert.Equal(t, waDevice, bound.Connection.DeviceID)
	create := a.wa.last("webhook.v1.WebhookService/CreateWebhook")
	assert.Equal(t, waDevice, create.Body["deviceId"])
	assert.Equal(t, []any{"message.matched"}, create.Body["eventTypes"])

	got, err := a.svcs.Channels.Get(in, a.conn.ID)
	require.NoError(t, err)
	assert.Equal(t, waEndpoint, got.WebhookEndpointID)
	assert.NotContains(t, string(got.SigningPrimarySealed), "whsec_first", "the secret is stored sealed")
	secrets, err := a.svcs.Channels.OpenSigning(in, got)
	require.NoError(t, err)
	assert.Equal(t, []string{"whsec_first"}, secrets.Signing)
	assert.True(t, a.verifies(t, "whsec_first"), "a signed delivery reaches ingest")

	opened, key, err := a.svcs.Channels.Open(in, a.conn.ID)
	require.NoError(t, err)
	_, err = a.svcs.ChannelProvider.Send(in, *opened, key, channel.Reply{To: "628111222333", Text: "halo", IdempotencyKey: "run:R1:0"})
	require.NoError(t, err)
	send := a.wa.last("message.v1.MessageService/Send")
	assert.Equal(t, waDevice, send.Body["deviceId"])
	assert.Equal(t, 1, a.wa.count("message.v1.MessageService/Send"))

	a.signInToGOpenWA(t, sid)
	a.bind(t, sid, waDevice)
	a.drainOutbox(t)
	assert.Equal(t, 1, a.wa.rotated, "a reconnect reuses the endpoint and rotates its secret")
	assert.Zero(t, a.wa.count("webhook.v1.WebhookService/DeleteWebhook"), "a reconnect never deletes the webhook")
	assert.Equal(t, 1, a.idp.Revocations(), "only the replaced refresh token is revoked")
	assert.True(t, a.verifies(t, "whsec_rotated_1"), "inbound verifies with the new secret")
}

func TestOpenwaConnect_MemberRemovalDeletesWebhookThenRevokes(t *testing.T) {
	a := newOpenwaApp(t)
	sid, bobID := a.signInBob(t)
	a.signInToGOpenWA(t, sid)
	a.bind(t, sid, waDevice)
	require.Zero(t, a.idp.Revocations())

	root, err := a.svcs.Users.ByEmail(t.Context(), "root@example.com")
	require.NoError(t, err)
	require.NoError(t, a.svcs.Members.Remove(t.Context(), member.Requester{UserID: root.ID}, a.orgID, bobID))
	a.drainOutbox(t)

	require.Equal(t, 1, a.wa.count("webhook.v1.WebhookService/DeleteWebhook"))
	del := a.wa.last("webhook.v1.WebhookService/DeleteWebhook")
	assert.Equal(t, waEndpoint, del.Body["id"])
	assert.Zero(t, del.Revocations, "the webhook goes before the issuer sees the revocation")
	assert.Equal(t, 1, a.idp.Revocations())
}

func TestOpenwaConnect_ChangingTheDeviceIsRefusedBeforeAnyRequest(t *testing.T) {
	a := newOpenwaApp(t)
	sid := a.signInRoot(t)
	in := a.in(t)
	a.signInToGOpenWA(t, sid)
	a.bind(t, sid, waDevice)

	c, err := a.svcs.Channels.Get(in, a.conn.ID)
	require.NoError(t, err)
	before := len(a.wa.procs())

	_, err = a.svcs.Channels.Update(in, c.ID, channel.Input{BaseURL: c.BaseURL, OpenWAOrg: c.OpenWAOrg, OpenWAProject: c.OpenWAProject, DeviceID: waDevice2}, nil)

	require.True(t, channel.IsInvalidError(err), "%v", err)
	assert.Len(t, a.wa.procs(), before, "nothing reaches GOpenWA")
	got, err := a.svcs.Channels.Get(in, c.ID)
	require.NoError(t, err)
	assert.Equal(t, waDevice, got.DeviceID, "the pinned device stays")
	a.drainOutbox(t)
	assert.Zero(t, a.wa.count("webhook.v1.WebhookService/DeleteWebhook"))
	assert.Zero(t, a.wa.count("message.v1.MessageService/Send"))
}
