package oauthgrant

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/altalune-id/oauthrs"
	"github.com/altalune-id/oidcrp"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/outbox"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/sealer"
)

const (
	testIssuer   = "https://idp.example.com"
	testClientID = "oagent"
	testSubject  = "sub-1"
	testPerm     = "mcpserver:write"
	testSID      = "sid-1"
)

type fakeUOW struct{}

func (fakeUOW) RunInTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

type fakeProvider struct {
	mu sync.Mutex

	meta            *oidcrp.Metadata
	metaErr         error
	scopesSupported []string
	scopesErr       error
	authErr         error
	exchangeSet     *oidcrp.TokenSet
	exchangeErr     error
	refreshSet      *oidcrp.TokenSet
	refreshErr      error
	revokeErr       error

	metadataCalls, exchangeCalls, refreshCalls int
	authReq                                    oidcrp.AuthRequest
	exchangeReq                                oidcrp.AuthRequest
	refreshPrev                                oidcrp.TokenSet
	revoked                                    []string
}

func (p *fakeProvider) Metadata(context.Context) (*oidcrp.Metadata, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.metadataCalls++
	return p.meta, p.metaErr
}

func (p *fakeProvider) AuthCodeURL(_ context.Context, req oidcrp.AuthRequest) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.authReq = req
	if p.authErr != nil {
		return "", p.authErr
	}
	return testIssuer + "/authorize?state=" + url.QueryEscape(req.State), nil
}

func (p *fakeProvider) ExchangeTokens(_ context.Context, _ oidcrp.Callback, req oidcrp.AuthRequest) (*oidcrp.TokenSet, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.exchangeCalls++
	p.exchangeReq = req
	return p.exchangeSet, p.exchangeErr
}

func (p *fakeProvider) Refresh(_ context.Context, prev oidcrp.TokenSet) (*oidcrp.TokenSet, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refreshCalls++
	p.refreshPrev = prev
	return p.refreshSet, p.refreshErr
}

func (p *fakeProvider) Revoke(_ context.Context, token, _ string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.revoked = append(p.revoked, token)
	return p.revokeErr
}

func (p *fakeProvider) ScopesSupported(context.Context) ([]string, error) {
	return p.scopesSupported, p.scopesErr
}

type fakeAccess struct {
	mu    sync.Mutex
	perms map[uuid.UUID][]string
}

func (a *fakeAccess) Permissions(_ context.Context, _, userID uuid.UUID) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.perms[userID], nil
}

func (a *fakeAccess) PermissionsIn(ctx context.Context, orgID, userID uuid.UUID) ([]string, error) {
	return a.Permissions(ctx, orgID, userID)
}

func (a *fakeAccess) set(userID uuid.UUID, perms ...string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if perms == nil {
		delete(a.perms, userID)
		return
	}
	a.perms[userID] = perms
}

type fakeIdentity struct{ iss, sub map[uuid.UUID]string }

func (i fakeIdentity) IDP(_ context.Context, userID uuid.UUID) (string, string, error) {
	return i.iss[userID], i.sub[userID], nil
}

type queued struct {
	entry  outbox.Entry
	tenant tenant.Context
}

type fakeEnqueuer struct {
	mu      sync.Mutex
	entries []queued
	err     error
}

func (e *fakeEnqueuer) Enqueue(ctx context.Context, entry outbox.Entry) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err != nil {
		return e.err
	}
	e.entries = append(e.entries, queued{entry: entry, tenant: tenant.Peek(ctx)})
	return nil
}

type fakeFinisher struct {
	conns    []Connection
	targetID uuid.UUID
	err      error
}

func (f *fakeFinisher) Finish(_ context.Context, c Connection) (uuid.UUID, error) {
	f.conns = append(f.conns, c)
	return f.targetID, f.err
}

type fakeReleaser struct {
	mu        sync.Mutex
	data      json.RawMessage
	err       error
	snapshots []Target
	releases  []releaseCall
}

type releaseCall struct {
	data  json.RawMessage
	token string
}

func (r *fakeReleaser) Snapshot(_ context.Context, t Target) (json.RawMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshots = append(r.snapshots, t)
	return r.data, r.err
}

func (r *fakeReleaser) Release(_ context.Context, data json.RawMessage, token string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.releases = append(r.releases, releaseCall{data: data, token: token})
	return r.err
}

type memStore struct {
	mu      sync.Mutex
	pending map[uuid.UUID]*Pending
	grants  map[Target]*Grant
	saves   int
	deletes int
	lockErr error
	onLock  func(g *Grant)
}

func newMemStore() *memStore {
	return &memStore{pending: map[uuid.UUID]*Pending{}, grants: map[Target]*Grant{}}
}

func (s *memStore) SavePending(_ context.Context, p *Pending) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *p
	s.pending[p.ID] = &cp
	return nil
}

func (s *memStore) SweepPending(_ context.Context, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, p := range s.pending {
		if !p.ExpiresAt.After(now) {
			delete(s.pending, id)
		}
	}
	return nil
}

func (s *memStore) ResolvePending(_ context.Context, stateHash []byte) (uuid.UUID, uuid.UUID, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.pending {
		if string(p.StateHash) == string(stateHash) {
			return p.ID, p.OrgID, p.ReturnPath, nil
		}
	}
	return uuid.Nil, uuid.Nil, "", &NotFoundError{}
}

func (s *memStore) TakePending(_ context.Context, id uuid.UUID) (*Pending, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pending[id]
	if !ok {
		return nil, &NotFoundError{}
	}
	delete(s.pending, id)
	return p, nil
}

func (s *memStore) ByTarget(_ context.Context, t Target) (*Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.grants[t]
	if !ok {
		return nil, &NotFoundError{}
	}
	cp := *g
	return &cp, nil
}

func (s *memStore) LockByTarget(_ context.Context, t Target) (*Grant, error) {
	if s.lockErr != nil {
		return nil, s.lockErr
	}
	s.mu.Lock()
	if _, ok := s.grants[t]; !ok {
		s.mu.Unlock()
		return nil, nil
	}
	hook := s.onLock
	s.onLock = nil
	s.mu.Unlock()
	if hook != nil {
		hook(s.grants[t])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *s.grants[t]
	return &cp, nil
}

func (s *memStore) LockConnected(_ context.Context, orgID, userID uuid.UUID) ([]*Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Grant
	for _, g := range s.grants {
		if g.OrgID != orgID || g.Status != StatusOK || (userID != uuid.Nil && g.ConnectedBy != userID) {
			continue
		}
		cp := *g
		out = append(out, &cp)
	}
	slices.SortFunc(out, func(a, b *Grant) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	return out, nil
}

func (s *memStore) Save(_ context.Context, g *Grant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves++
	cp := *g
	s.grants[g.Target] = &cp
	return nil
}

func (s *memStore) Delete(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletes++
	for t, g := range s.grants {
		if g.ID == id {
			delete(s.grants, t)
		}
	}
	return nil
}

func (s *memStore) grant(t Target) *Grant {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g, ok := s.grants[t]; ok {
		cp := *g
		return &cp
	}
	return nil
}

func (s *memStore) pendingCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending)
}

func prmServer(t *testing.T, doc oauthrs.ProtectedResource) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		d := doc
		switch {
		case d.Resource == "":
			d.Resource = srv.URL + "/mcp"
		case d.Resource[0] == '+':
			d.Resource = srv.URL + "/mcp" + d.Resource[1:]
		}
		w.Header().Set("Content-Type", "application/json")
		assert.NoError(t, json.NewEncoder(w).Encode(d))
	}))
	t.Cleanup(srv.Close)
	return srv
}

type env struct {
	svc      *Service
	store    *memStore
	prov     *fakeProvider
	access   *fakeAccess
	outbox   *fakeEnqueuer
	finisher *fakeFinisher
	sealer   sealer.Sealer
	now      time.Time

	orgID, projectID, userID, targetID uuid.UUID
	resource                           string
}

func newEnv(t *testing.T, doc oauthrs.ProtectedResource) *env {
	t.Helper()
	if doc.AuthorizationServers == nil {
		doc.AuthorizationServers = []string{testIssuer}
	}
	prm := prmServer(t, doc)
	e := &env{
		store:    newMemStore(),
		prov:     &fakeProvider{},
		access:   &fakeAccess{perms: map[uuid.UUID][]string{}},
		outbox:   &fakeEnqueuer{},
		finisher: &fakeFinisher{},
		sealer:   testSealer(t),
		now:      time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		orgID:    uuid.New(), projectID: uuid.New(), userID: uuid.New(), targetID: uuid.New(),
	}
	e.resource = prm.URL + "/mcp"
	e.finisher.targetID = e.targetID
	e.prov.meta = &oidcrp.Metadata{
		Issuer: testIssuer, AuthorizationResponseISSParams: true, CodeChallengeMethodsSupported: []string{"S256"},
	}
	e.prov.exchangeSet = e.tokenSet()
	e.access.set(e.userID, testPerm)

	svc := NewService(e.store, fakeUOW{}, func(context.Context, string, error, ...any) *apperror.AppError { return nil }, Config{
		Issuer: testIssuer, ClientID: testClientID, ClientSecret: "secret", RedirectURI: "https://oagent.example.com" + CallbackPath,
		Headroom: 5 * time.Minute, HTTPClient: http.DefaultClient, ResourceClient: prm.Client(),
	})
	svc.WithSealer(e.sealer).
		WithAccess(e.access).
		WithIdentity(fakeIdentity{iss: map[uuid.UUID]string{e.userID: testIssuer}, sub: map[uuid.UUID]string{e.userID: testSubject}}).
		WithOutbox(e.outbox).
		WithFinisher(TargetMCPServer, e.finisher).
		WithClock(func() time.Time { return e.now })
	svc.newProvider = func(string, []string) provider { return e.prov }
	e.svc = svc
	return e
}

func (e *env) tokenSet() *oidcrp.TokenSet {
	return &oidcrp.TokenSet{
		AccessToken: "access-1", RefreshToken: "refresh-1", ExpiresAt: e.now.Add(15 * time.Minute),
		Scopes: []string{"openid", "offline_access", "yasaku:read", "yasaku:write"},
		IDToken: &oidcrp.IDToken{
			Issuer: testIssuer, Subject: testSubject, Email: "ana@example.com", EmailVerified: true,
		},
	}
}

func (e *env) ctx() context.Context {
	return tenant.Into(context.Background(), tenant.Context{OrgID: e.orgID, ProjectID: e.projectID, UserID: e.userID})
}

func (e *env) beginInput() BeginInput {
	return BeginInput{
		OrgID: e.orgID, ProjectID: e.projectID, UserID: e.userID, SessionID: testSID, LoginHint: "ana@example.com",
		Target:   PendingTarget{Kind: TargetMCPServer, Ref: "yasaku"},
		Resource: e.resource, Scopes: []string{"yasaku:read", "yasaku:write", "offline_access"},
		Permission: testPerm, ReturnPath: "/console/o/acme/projects/web/settings/integrations",
	}
}

func (e *env) begin(t *testing.T) (state string) {
	t.Helper()
	u, err := e.svc.Begin(e.ctx(), e.beginInput())
	require.NoError(t, err)
	parsed, err := url.Parse(u)
	require.NoError(t, err)
	return parsed.Query().Get("state")
}

func (e *env) callback(state string) url.Values {
	return url.Values{"state": {state}, "code": {"code-1"}, "iss": {testIssuer}}
}

func (e *env) target() Target { return Target{Kind: TargetMCPServer, ID: e.targetID} }

func (e *env) seedGrant(t *testing.T, mod func(g *Grant)) *Grant {
	t.Helper()
	g := &Grant{
		ID: uuid.New(), OrgID: e.orgID, ProjectID: e.projectID, Target: e.target(),
		Issuer: testIssuer, Resource: e.resource, ClientID: testClientID,
		Scopes:     []string{"openid", "offline_access", "yasaku:read"},
		Permission: testPerm, Subject: testSubject, Email: "ana@example.com",
		Status: StatusOK, ConnectedBy: e.userID, CreatedAt: e.now.Add(-time.Hour), UpdatedAt: e.now.Add(-time.Hour),
	}
	var err error
	g.RefreshSealed, err = sealRefresh(e.sealer, e.orgID, g.ID, "refresh-1")
	require.NoError(t, err)
	g.AccessSealed, err = sealAccess(e.sealer, e.orgID, g.ID, "access-1")
	require.NoError(t, err)
	exp := e.now.Add(10 * time.Minute)
	g.AccessExpiresAt = &exp
	if mod != nil {
		mod(g)
	}
	require.NoError(t, e.store.Save(e.ctx(), g))
	e.store.saves = 0
	return g
}
