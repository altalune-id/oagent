//go:build integration

package oauthgrant

import (
	"bytes"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/altalune-id/oauthrs"
	"github.com/altalune-id/oidcrp/oidcrptest"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/outbox"
	"altalune.id/oagent/internal/kernel/tenant"
)

type refreshCounter struct {
	base      http.RoundTripper
	refreshes atomic.Int32
}

func (c *refreshCounter) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodPost && r.URL.Path == "/token" && r.Body != nil {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if bytes.Contains(body, []byte("grant_type=refresh_token")) {
			c.refreshes.Add(1)
		}
	}
	return c.base.RoundTrip(r)
}

type pgService struct {
	svc      *Service
	f        *pgFixture
	sc       pgScope
	idp      *oidcrptest.IDP
	counter  *refreshCounter
	finisher *fakeFinisher
	resource string
}

func newPgService(t *testing.T, headroom time.Duration) *pgService {
	t.Helper()
	f := newPgFixture(t)
	sc := f.seedScope(t)
	idp := oidcrptest.New(t)
	idp.User = oidcrptest.User{Subject: testSubject, Email: "ana@example.com", EmailVerified: true, Name: "Ana"}
	prm := prmServer(t, oauthrs.ProtectedResource{AuthorizationServers: []string{idp.Issuer()}})

	counter := &refreshCounter{base: idp.Client().Transport}
	cfg := realConfig(idp)
	cfg.Headroom = headroom
	cfg.HTTPClient = &http.Client{Transport: counter}
	cfg.ResourceClient = prm.Client()

	access := &fakeAccess{perms: map[uuid.UUID][]string{sc.userID: {testPerm}}}
	finisher := &fakeFinisher{targetID: uuid.New()}
	svc := NewService(f.store, db.NewTransactor(f.pool), nil, cfg).
		WithSealer(testSealer(t)).
		WithAccess(access).
		WithIdentity(fakeIdentity{iss: map[uuid.UUID]string{sc.userID: idp.Issuer()}, sub: map[uuid.UUID]string{sc.userID: testSubject}}).
		WithOutbox(outbox.NewStore(f.pool, f.schema, "")).
		WithFinisher(TargetMCPServer, finisher)
	return &pgService{svc: svc, f: f, sc: sc, idp: idp, counter: counter, finisher: finisher, resource: prm.URL + "/mcp"}
}

func (p *pgService) scope() tenant.Context {
	return tenant.Context{OrgID: p.sc.orgID, ProjectID: p.sc.projectID, UserID: p.sc.userID}
}

func (p *pgService) connect(t *testing.T) {
	t.Helper()
	ctx := tenant.Into(t.Context(), p.scope())
	authURL, err := p.svc.Begin(ctx, BeginInput{
		OrgID: p.sc.orgID, ProjectID: p.sc.projectID, UserID: p.sc.userID, SessionID: testSID,
		Target:   PendingTarget{Kind: TargetMCPServer, Ref: "yasaku"},
		Resource: p.resource, Scopes: []string{"offline_access"}, Permission: testPerm, ReturnPath: "/console/x",
	})
	require.NoError(t, err)
	ret, err := p.svc.Complete(ctx, testSID, p.sc.userID, p.idp.Authorize(authURL))
	require.NoError(t, err)
	assert.Equal(t, "/console/x", ret)
}

func TestConnect_EndToEnd(t *testing.T) {
	p := newPgService(t, 20*time.Minute)
	p.connect(t)
	ctx := tenant.Into(t.Context(), p.scope())
	target := Target{Kind: TargetMCPServer, ID: p.finisher.targetID}

	assert.Equal(t, p.resource, p.idp.Resources().Authorize)
	assert.Equal(t, p.resource, p.idp.Resources().Code)

	g, err := p.f.store.ByTarget(ctx, target)
	require.NoError(t, err)
	assert.Equal(t, StatusOK, g.Status)
	assert.Equal(t, testSubject, g.Subject)
	assert.Equal(t, p.sc.userID, g.ConnectedBy)
	refresh, err := openRefresh(p.svc.sealer, g.OrgID, g.ID, g.RefreshSealed)
	require.NoError(t, err)
	access, err := openAccess(p.svc.sealer, g.OrgID, g.ID, g.AccessSealed)
	require.NoError(t, err)
	assert.NotEmpty(t, refresh)
	assert.False(t, bytes.Contains(g.RefreshSealed, []byte(refresh)))
	assert.False(t, bytes.Contains(g.AccessSealed, []byte(access)))

	next, err := p.svc.AccessToken(ctx, target, p.resource)
	require.NoError(t, err)
	assert.NotEqual(t, access, next)
	assert.Equal(t, p.resource, p.idp.Resources().Refresh)
}

func TestAccessToken_ConcurrentTurnsRefreshOnce(t *testing.T) {
	p := newPgService(t, 20*time.Minute)
	p.connect(t)
	ctx := tenant.Into(t.Context(), p.scope())
	target := Target{Kind: TargetMCPServer, ID: p.finisher.targetID}

	var (
		wg     sync.WaitGroup
		tokens [2]string
		errs   [2]error
		start  = make(chan struct{})
	)
	for i := range tokens {
		wg.Go(func() {
			<-start
			tokens[i], errs[i] = p.svc.AccessToken(ctx, target, p.resource)
		})
	}
	close(start)
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	assert.NotEmpty(t, tokens[0])
	assert.Equal(t, tokens[0], tokens[1])
	assert.Equal(t, int32(1), p.counter.refreshes.Load())
	g, err := p.f.store.ByTarget(ctx, target)
	require.NoError(t, err)
	assert.Equal(t, StatusOK, g.Status)
}
