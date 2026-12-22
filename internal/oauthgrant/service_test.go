package oauthgrant

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/altalune-id/oauthrs"
	"github.com/altalune-id/oidcrp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func refusedReason(t *testing.T, err error) RefusedReason {
	t.Helper()
	ref, ok := errors.AsType[*ConnectRefusedError](err)
	require.True(t, ok, "want a refusal, got %v", err)
	return ref.Reason
}

func reconnectReason(t *testing.T, err error) Reason {
	t.Helper()
	rec, ok := errors.AsType[*ReconnectNeededError](err)
	require.True(t, ok, "want a reconnect, got %v", err)
	return rec.Reason
}

func TestBegin_RefusesWithoutPermission(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.access.set(e.userID, "mcpserver:read")
	_, err := e.svc.Begin(e.ctx(), e.beginInput())
	assert.Equal(t, RefusedForbidden, refusedReason(t, err))
	assert.Zero(t, e.store.pendingCount())
}

func TestBegin_RefusesResourceMismatch(t *testing.T) {
	t.Run("resource with a trailing slash", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{Resource: "+/"})
		_, err := e.svc.Begin(e.ctx(), e.beginInput())
		assert.Equal(t, RefusedResourceMismatch, refusedReason(t, err))
		assert.Zero(t, e.store.pendingCount())
	})
	t.Run("issuer missing from authorization_servers", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{AuthorizationServers: []string{"https://other.example.com"}})
		_, err := e.svc.Begin(e.ctx(), e.beginInput())
		assert.Equal(t, RefusedResourceMismatch, refusedReason(t, err))
	})
	t.Run("configured issuer with a trailing slash matches the bare one", func(t *testing.T) {
		e := newEnv(t, oauthrs.ProtectedResource{AuthorizationServers: []string{testIssuer}})
		e.svc.cfg.Issuer = testIssuer + "/"
		_, err := e.svc.Begin(e.ctx(), e.beginInput())
		assert.NoError(t, err)
	})
}

func TestBegin_RefusesNoIssSupport(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.prov.meta.AuthorizationResponseISSParams = false
	_, err := e.svc.Begin(e.ctx(), e.beginInput())
	assert.Equal(t, RefusedISSUnsupported, refusedReason(t, err))
}

func TestBegin_RefusesNoS256(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.prov.meta.CodeChallengeMethodsSupported = []string{"plain"}
	_, err := e.svc.Begin(e.ctx(), e.beginInput())
	assert.Equal(t, RefusedPKCEUnsupported, refusedReason(t, err))
}

func TestBegin_RefusesWithoutOfflineAccess(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.prov.scopesSupported = []string{"openid"}
	_, err := e.svc.Begin(e.ctx(), e.beginInput())
	assert.Equal(t, RefusedNoRefreshToken, refusedReason(t, err))
	assert.Zero(t, e.store.pendingCount())

	e.prov.scopesSupported = nil
	_, err = e.svc.Begin(e.ctx(), e.beginInput())
	assert.NoError(t, err)
	assert.Equal(t, 1, e.store.pendingCount())
}

func TestBegin_MetadataFailureIsFailed(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.prov.metaErr = errors.New("down")
	_, err := e.svc.Begin(e.ctx(), e.beginInput())
	assert.Equal(t, RefusedFailed, refusedReason(t, err))
}

func TestBegin_StoresHashesNotSecrets(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	require.NotEmpty(t, state)

	require.Equal(t, 1, e.store.pendingCount())
	var p *Pending
	for _, v := range e.store.pending {
		p = v
	}
	assert.Equal(t, hash(state), p.StateHash)
	assert.Equal(t, hash(testSID), p.SessionHash)
	assert.Equal(t, e.prov.authReq.Nonce, p.Nonce)
	assert.Equal(t, testIssuer, p.Issuer)
	assert.Equal(t, testClientID, p.ClientID)
	assert.Equal(t, e.resource, p.Resource)
	assert.Equal(t, []string{"openid", "yasaku:read", "yasaku:write", "offline_access"}, p.Scopes)
	assert.Equal(t, e.now.Add(PendingTTL), p.ExpiresAt)
	assert.NotContains(t, string(p.VerifierSealed), e.prov.authReq.CodeVerifier)
	verifier, err := openVerifier(e.sealer, e.orgID, p.ID, p.VerifierSealed)
	require.NoError(t, err)
	assert.Equal(t, e.prov.authReq.CodeVerifier, verifier)
	assert.NotEmpty(t, verifier)
	assert.Equal(t, "ana@example.com", e.prov.authReq.LoginHint)
}

func TestBegin_SweepsExpiredRows(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	old := &Pending{ID: uuid.New(), OrgID: e.orgID, ExpiresAt: e.now.Add(-time.Second)}
	require.NoError(t, e.store.SavePending(e.ctx(), old))
	e.begin(t)
	assert.Equal(t, 1, e.store.pendingCount())
}

func TestBegin_BadInputIsAnError(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	in := e.beginInput()
	in.ReturnPath = "console"
	_, err := e.svc.Begin(e.ctx(), in)
	require.Error(t, err)
	assert.False(t, IsExpectedError(err))
}

func TestComplete_ConnectsAndSealsTokens(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)

	ret, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	require.NoError(t, err)
	assert.Equal(t, "/console/o/acme/projects/web/settings/integrations", ret)

	require.Len(t, e.finisher.conns, 1)
	assert.Equal(t, Connection{
		OrgID: e.orgID, ProjectID: e.projectID, UserID: e.userID, Target: PendingTarget{Kind: TargetMCPServer, Ref: "yasaku"},
		Resource: e.resource, Subject: testSubject, Email: "ana@example.com",
	}, e.finisher.conns[0])

	g := e.store.grant(e.target())
	require.NotNil(t, g)
	assert.Equal(t, StatusOK, g.Status)
	assert.Empty(t, g.LastError)
	assert.Equal(t, e.userID, g.ConnectedBy)
	assert.Equal(t, testSubject, g.Subject)
	assert.Equal(t, e.resource, g.Resource)
	assert.Equal(t, testIssuer, g.Issuer)
	assert.Equal(t, testClientID, g.ClientID)
	assert.Equal(t, testPerm, g.Permission)
	assert.Equal(t, e.now, g.CreatedAt)
	require.NotNil(t, g.AccessExpiresAt)
	assert.Equal(t, e.now.Add(15*time.Minute), *g.AccessExpiresAt)
	assert.NotContains(t, string(g.RefreshSealed), "refresh-1")
	assert.NotContains(t, string(g.AccessSealed), "access-1")
	rt, err := openRefresh(e.sealer, e.orgID, g.ID, g.RefreshSealed)
	require.NoError(t, err)
	assert.Equal(t, "refresh-1", rt)
	at, err := openAccess(e.sealer, e.orgID, g.ID, g.AccessSealed)
	require.NoError(t, err)
	assert.Equal(t, "access-1", at)

	assert.Equal(t, hash(state), hash(e.prov.exchangeReq.State), "state is passed to the exchange")
	assert.NotEmpty(t, e.prov.exchangeReq.CodeVerifier)
	assert.Empty(t, e.outbox.entries)
	assert.Zero(t, e.store.pendingCount(), "single use")
}

func TestComplete_UnverifiedEmailIsDropped(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.prov.exchangeSet.IDToken.EmailVerified = false
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(e.begin(t)))
	require.NoError(t, err)
	assert.Empty(t, e.finisher.conns[0].Email)
	assert.Empty(t, e.store.grant(e.target()).Email)
}

func TestComplete_ReconnectRevokesTheOldRefreshToken(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	old := e.seedGrant(t, nil)
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(e.begin(t)))
	require.NoError(t, err)

	g := e.store.grant(e.target())
	assert.Equal(t, old.ID, g.ID, "the row is reused")
	require.Len(t, e.outbox.entries, 1)
	assert.Equal(t, "refresh-1", e.revokedToken(t, 0))
}

func TestComplete_RefusesUnknownOrEmptyState(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(""))
	assert.Equal(t, RefusedExpired, refusedReason(t, err))
	ret, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback("nope"))
	assert.Equal(t, RefusedExpired, refusedReason(t, err))
	assert.Empty(t, ret)
}

func TestComplete_RefusesAnotherSession(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	_, err := e.svc.Complete(e.ctx(), "other-sid", e.userID, e.callback(state))
	assert.Equal(t, RefusedExpired, refusedReason(t, err))
	assert.Zero(t, e.store.pendingCount(), "the row is gone")
	assert.Zero(t, e.prov.exchangeCalls)
}

func TestComplete_RefusesAnotherMember(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	_, err := e.svc.Complete(e.ctx(), testSID, uuid.New(), e.callback(state))
	assert.Equal(t, RefusedExpired, refusedReason(t, err))
	assert.Zero(t, e.prov.exchangeCalls)
}

func TestComplete_RefusesExpired(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.now = e.now.Add(PendingTTL)
	ret, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedExpired, refusedReason(t, err))
	assert.Equal(t, "/console/o/acme/projects/web/settings/integrations", ret)
	assert.Zero(t, e.prov.exchangeCalls)
}

func TestComplete_RefusesLostPermissionBeforeRedeem(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.access.set(e.userID, "mcpserver:read")
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedForbidden, refusedReason(t, err))
	assert.Zero(t, e.prov.exchangeCalls)
}

func TestComplete_RefusesIssuerOrClientChange(t *testing.T) {
	for name, mod := range map[string]func(e *env){
		"issuer": func(e *env) { e.svc.cfg.Issuer = "https://other.example.com" },
		"client": func(e *env) { e.svc.cfg.ClientID = "other" },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, oauthrs.ProtectedResource{})
			state := e.begin(t)
			mod(e)
			_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
			assert.Equal(t, RefusedFailed, refusedReason(t, err))
			assert.Zero(t, e.prov.exchangeCalls)
		})
	}
}

func TestComplete_RefusesNoIssSupport(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.prov.meta.AuthorizationResponseISSParams = false
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedISSUnsupported, refusedReason(t, err))
	assert.Zero(t, e.prov.exchangeCalls)
}

func TestComplete_RefusesNoRefreshToken(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.prov.exchangeSet.RefreshToken = ""
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedNoRefreshToken, refusedReason(t, err))
	assert.Nil(t, e.store.grant(e.target()))
	assert.Empty(t, e.outbox.entries)
}

func TestComplete_RefusesNarrowerScopes(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.prov.exchangeSet.Scopes = []string{"openid", "offline_access", "yasaku:read"}
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedNarrowerScopes, refusedReason(t, err))
	assert.Nil(t, e.store.grant(e.target()))
	require.Len(t, e.outbox.entries, 1)
	assert.Equal(t, "refresh-1", e.revokedToken(t, 0))
}

func TestComplete_IgnoresOpenIDAndOfflineInScopeCheck(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.prov.exchangeSet.Scopes = []string{"yasaku:read", "yasaku:write"}
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	require.NoError(t, err)
	assert.NotNil(t, e.store.grant(e.target()))
}

func TestComplete_RefusesIdentityMismatch(t *testing.T) {
	for name, mod := range map[string]func(e *env){
		"other subject": func(e *env) { e.prov.exchangeSet.IDToken.Subject = "service-account" },
		"other issuer":  func(e *env) { e.prov.exchangeSet.IDToken.Issuer = "https://other.example.com" },
		"no id token":   func(e *env) { e.prov.exchangeSet.IDToken = nil },
		"no link": func(e *env) {
			e.svc.WithIdentity(fakeIdentity{iss: map[uuid.UUID]string{}, sub: map[uuid.UUID]string{}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, oauthrs.ProtectedResource{})
			state := e.begin(t)
			mod(e)
			_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
			want := RefusedIdentityMismatch
			if name == "no id token" {
				want = RefusedFailed
			}
			assert.Equal(t, want, refusedReason(t, err))
			assert.Nil(t, e.store.grant(e.target()))
			assert.Empty(t, e.finisher.conns)
			require.Len(t, e.outbox.entries, 1, "the redeemed refresh token is revoked")
		})
	}
}

func TestComplete_AcceptsIssuerWithTrailingSlash(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.prov.exchangeSet.IDToken.Issuer = testIssuer + "/"
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.NoError(t, err)
}

func TestComplete_MapsCancel(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.prov.exchangeSet = nil
	e.prov.exchangeErr = &oidcrp.Error{Reason: oidcrp.ReasonCancelled}
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedCancelled, refusedReason(t, err))
}

func TestComplete_ExchangeFailureIsFailed(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.prov.exchangeSet = nil
	e.prov.exchangeErr = &oidcrp.Error{Reason: oidcrp.ReasonTokenExchange, OAuthError: "invalid_grant"}
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedFailed, refusedReason(t, err))
}

func TestComplete_FinisherRefusalPassesThroughAndRevokes(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.finisher.err = &ConnectRefusedError{Reason: RefusedTargetConflict}
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedTargetConflict, refusedReason(t, err))
	assert.Nil(t, e.store.grant(e.target()))
	require.Len(t, e.outbox.entries, 1)
	assert.Equal(t, "refresh-1", e.revokedToken(t, 0))
}

func TestComplete_LostPermissionAtFinishRevokes(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.prov.exchangeSet.RefreshToken = "refresh-1"
	calls := 0
	e.svc.WithAccess(accessFunc(func() []string {
		calls++
		if calls >= 2 {
			return []string{"mcpserver:read"}
		}
		return []string{testPerm}
	}))
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedForbidden, refusedReason(t, err))
	assert.Nil(t, e.store.grant(e.target()))
	assert.Len(t, e.outbox.entries, 1)
}

type accessFunc func() []string

func (f accessFunc) Permissions(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
	return f(), nil
}

func (f accessFunc) PermissionsIn(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
	return f(), nil
}

func (e *env) revokedToken(t *testing.T, i int) string {
	t.Helper()
	entry := e.outbox.entries[i].entry
	assert.Equal(t, RevokeTarget, entry.Target)
	var payload revokePayload
	require.NoError(t, json.Unmarshal(entry.Payload, &payload))
	assert.Equal(t, testIssuer, payload.Issuer)
	sealed, err := base64.RawURLEncoding.DecodeString(payload.Token)
	require.NoError(t, err)
	token, err := openRevoke(e.sealer, entry.OrgID, entry.ID, sealed)
	require.NoError(t, err)
	assert.False(t, bytes.Contains(entry.Payload, []byte(token)), "the payload holds no plain token")
	assert.Equal(t, e.orgID, e.outbox.entries[i].tenant.OrgID)
	assert.Equal(t, e.projectID, e.outbox.entries[i].tenant.ProjectID, "the outbox needs the project on ctx")
	assert.NotEmpty(t, entry.PublicID)
	assert.NotEqual(t, uuid.Nil, entry.EventID)
	assert.NotEmpty(t, entry.EventPublicID)
	return token
}

func TestAccessToken_ReturnsUsableTokenWithoutRefresh(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	tok, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	require.NoError(t, err)
	assert.Equal(t, "access-1", tok)
	assert.Zero(t, e.prov.refreshCalls)
	assert.Zero(t, e.store.saves)
}

func TestAccessToken_NoExpiryIsUsable(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, func(g *Grant) { g.AccessExpiresAt = nil })
	tok, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	require.NoError(t, err)
	assert.Equal(t, "access-1", tok)
}

func (e *env) nearExpiry(g *Grant) {
	exp := e.now.Add(time.Minute)
	g.AccessExpiresAt = &exp
}

func TestAccessToken_RefreshesAndRotates(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, e.nearExpiry)
	e.prov.refreshSet = &oidcrp.TokenSet{AccessToken: "access-2", RefreshToken: "refresh-2", ExpiresAt: e.now.Add(15 * time.Minute)}

	tok, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	require.NoError(t, err)
	assert.Equal(t, "access-2", tok)
	assert.Equal(t, 1, e.prov.refreshCalls)
	assert.Equal(t, "refresh-1", e.prov.refreshPrev.RefreshToken)
	assert.Equal(t, []string{"openid", "offline_access", "yasaku:read"}, e.prov.refreshPrev.Scopes)

	g := e.store.grant(e.target())
	rt, err := openRefresh(e.sealer, e.orgID, g.ID, g.RefreshSealed)
	require.NoError(t, err)
	assert.Equal(t, "refresh-2", rt)
	at, err := openAccess(e.sealer, e.orgID, g.ID, g.AccessSealed)
	require.NoError(t, err)
	assert.Equal(t, "access-2", at)
	assert.Equal(t, e.now, g.UpdatedAt)
	require.NotNil(t, g.AccessExpiresAt)
	assert.Equal(t, e.now.Add(15*time.Minute), *g.AccessExpiresAt)
	assert.Equal(t, StatusOK, g.Status)
}

func TestAccessToken_RefreshesWhenAccessTokenIsMissing(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, func(g *Grant) { g.AccessSealed, g.AccessExpiresAt = nil, nil })
	e.prov.refreshSet = &oidcrp.TokenSet{AccessToken: "access-2", RefreshToken: "refresh-2"}
	tok, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	require.NoError(t, err)
	assert.Equal(t, "access-2", tok)
	assert.Nil(t, e.store.grant(e.target()).AccessExpiresAt, "a token with no expiry stores none")
}

func TestAccessToken_NoGrantNeedsReconnect(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	assert.Equal(t, ReasonDisconnected, reconnectReason(t, err))
}

func TestAccessToken_EndedGrantKeepsItsReason(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, func(g *Grant) {
		g.Status, g.LastError = StatusReconnectNeeded, ReasonMemberRemoved
		g.RefreshSealed, g.AccessSealed, g.AccessExpiresAt = nil, nil, nil
	})
	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	assert.Equal(t, ReasonMemberRemoved, reconnectReason(t, err))
}

func TestAccessToken_InvalidGrantMarksReconnect(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, e.nearExpiry)
	e.prov.refreshErr = &oidcrp.Error{Reason: oidcrp.ReasonTokenExchange, OAuthError: "invalid_grant"}

	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	assert.Equal(t, ReasonInvalidGrant, reconnectReason(t, err))
	g := e.store.grant(e.target())
	assert.Equal(t, StatusReconnectNeeded, g.Status)
	assert.Equal(t, ReasonInvalidGrant, g.LastError)
	assert.Nil(t, g.RefreshSealed)
	assert.Nil(t, g.AccessSealed)
	assert.Nil(t, g.AccessExpiresAt)
	assert.Empty(t, e.outbox.entries, "a spent token is not revoked")

	_, err = e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	assert.Equal(t, ReasonInvalidGrant, reconnectReason(t, err))
	assert.Equal(t, 1, e.prov.refreshCalls)
}

func TestAccessToken_SavesRotatedTokenOnFailedCheck(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, e.nearExpiry)
	e.prov.refreshSet = &oidcrp.TokenSet{RefreshToken: "refresh-2"}
	e.prov.refreshErr = &oidcrp.Error{Reason: oidcrp.ReasonTokenExchange, Err: errors.New("no access_token")}

	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	require.Error(t, err)
	assert.False(t, IsExpectedError(err), "a failed check is transient")
	g := e.store.grant(e.target())
	assert.Equal(t, StatusOK, g.Status)
	rt, openErr := openRefresh(e.sealer, e.orgID, g.ID, g.RefreshSealed)
	require.NoError(t, openErr)
	assert.Equal(t, "refresh-2", rt)
	assert.Nil(t, g.AccessSealed, "the stale access token is dropped")
}

func TestAccessToken_TransientRefreshErrorChangesNothing(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, e.nearExpiry)
	e.prov.refreshErr = &oidcrp.Error{Reason: oidcrp.ReasonTimeout}
	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	require.Error(t, err)
	assert.False(t, IsExpectedError(err))
	assert.Zero(t, e.store.saves)
}

func TestAccessToken_RefusesOtherResource(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource+"/other")
	assert.Equal(t, ReasonURLChanged, reconnectReason(t, err))
	assert.Zero(t, e.store.saves)
	assert.Equal(t, StatusOK, e.store.grant(e.target()).Status)
}

func TestAccessToken_IssuerChanged(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, e.nearExpiry)
	e.svc.cfg.Issuer = "https://other.example.com"
	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	assert.Equal(t, ReasonIssuerChanged, reconnectReason(t, err))
	g := e.store.grant(e.target())
	assert.Equal(t, StatusReconnectNeeded, g.Status)
	assert.Equal(t, ReasonIssuerChanged, g.LastError)
	assert.Empty(t, e.outbox.entries)
	assert.Zero(t, e.prov.refreshCalls)
}

func TestAccessToken_LockTimeoutIsBusy(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, e.nearExpiry)
	e.store.lockErr = fmt.Errorf("%w", &pgconn.PgError{Code: "55P03"})
	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	assert.True(t, IsBusyError(err), "got %v", err)
	assert.Zero(t, e.prov.refreshCalls)
}

func TestAccessToken_OtherLockErrorIsNotBusy(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, e.nearExpiry)
	e.store.lockErr = errors.New("boom")
	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	require.Error(t, err)
	assert.False(t, IsBusyError(err))
}

func TestAccessToken_WaiterReusesTokenRefreshedAfterItStarted(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, e.nearExpiry)
	e.store.onLock = func(g *Grant) {
		e.store.mu.Lock()
		defer e.store.mu.Unlock()
		sealed, err := sealAccess(e.sealer, e.orgID, g.ID, "access-fresh")
		require.NoError(t, err)
		exp := e.now.Add(time.Minute)
		g.AccessSealed, g.AccessExpiresAt, g.UpdatedAt = sealed, &exp, e.now.Add(time.Second)
	}
	tok, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	require.NoError(t, err)
	assert.Equal(t, "access-fresh", tok)
	assert.Zero(t, e.prov.refreshCalls, "the second caller does not spend the rotated refresh token")
}

func TestAccessToken_WaiterRefreshesWhenNothingNewerLanded(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, e.nearExpiry)
	e.prov.refreshSet = &oidcrp.TokenSet{AccessToken: "access-2", RefreshToken: "refresh-2"}
	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	require.NoError(t, err)
	assert.Equal(t, 1, e.prov.refreshCalls)
}

func TestAccessToken_UnopenableRefreshTokenNeedsReconnect(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, func(g *Grant) {
		e.nearExpiry(g)
		g.RefreshSealed = []byte("garbage")
	})
	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	assert.Equal(t, ReasonInvalidGrant, reconnectReason(t, err))
	assert.Zero(t, e.prov.refreshCalls)
}

func TestFind_ReturnsViewOrNil(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	v, err := e.svc.Find(e.ctx(), e.target())
	require.NoError(t, err)
	assert.Nil(t, v)

	g := e.seedGrant(t, nil)
	v, err = e.svc.Find(e.ctx(), e.target())
	require.NoError(t, err)
	assert.Equal(t, &View{
		Target: g.Target, Status: StatusOK, Issuer: testIssuer, Subject: testSubject, Email: "ana@example.com",
		ConnectedBy: e.userID, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}, v)
}

func TestRevoke_EndsGrantAndQueuesRevoke(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	require.NoError(t, e.svc.Revoke(e.ctx(), e.target(), ReasonDisconnected))

	g := e.store.grant(e.target())
	assert.Equal(t, StatusReconnectNeeded, g.Status)
	assert.Equal(t, ReasonDisconnected, g.LastError)
	assert.Nil(t, g.RefreshSealed)
	assert.Nil(t, g.AccessSealed)
	assert.Nil(t, g.AccessExpiresAt)
	assert.Equal(t, e.now, g.UpdatedAt)
	require.Len(t, e.outbox.entries, 1)
	assert.Equal(t, "refresh-1", e.revokedToken(t, 0))

	require.NoError(t, e.svc.Revoke(e.ctx(), e.target(), ReasonURLChanged))
	assert.Len(t, e.outbox.entries, 1, "an ended grant is left alone")
	assert.Equal(t, ReasonDisconnected, e.store.grant(e.target()).LastError)
}

func TestRevoke_AbsentIsNil(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	require.NoError(t, e.svc.Revoke(e.ctx(), e.target(), ReasonDisconnected))
	assert.Zero(t, e.store.saves)
}

func TestDelete_QueuesRevokeAndRemovesRow(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	require.NoError(t, e.svc.Delete(e.ctx(), e.target()))
	assert.Nil(t, e.store.grant(e.target()))
	require.Len(t, e.outbox.entries, 1)
	assert.Equal(t, "refresh-1", e.revokedToken(t, 0))
	require.NoError(t, e.svc.Delete(e.ctx(), e.target()), "absent is nil")
}

func TestDelete_EndedGrantQueuesNothing(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, func(g *Grant) {
		g.Status, g.LastError = StatusReconnectNeeded, ReasonInvalidGrant
		g.RefreshSealed, g.AccessSealed, g.AccessExpiresAt = nil, nil, nil
	})
	require.NoError(t, e.svc.Delete(e.ctx(), e.target()))
	assert.Empty(t, e.outbox.entries)
	assert.Nil(t, e.store.grant(e.target()))
}

func TestDelete_UnopenableRefreshTokenSkipsTheRevoke(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, func(g *Grant) { g.RefreshSealed = []byte("garbage") })
	require.NoError(t, e.svc.Delete(e.ctx(), e.target()))
	assert.Empty(t, e.outbox.entries)
	assert.Nil(t, e.store.grant(e.target()))
}

func TestRevokeLostAccess_KeepsHolders(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	require.NoError(t, e.svc.RevokeLostAccess(e.ctx(), e.orgID, e.userID))
	assert.Equal(t, StatusOK, e.store.grant(e.target()).Status)
	assert.Empty(t, e.outbox.entries)
}

func TestRevokeLostAccess_RevokesNonMember(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	e.access.set(e.userID)
	require.NoError(t, e.svc.RevokeLostAccess(e.ctx(), e.orgID, e.userID))
	g := e.store.grant(e.target())
	assert.Equal(t, StatusReconnectNeeded, g.Status)
	assert.Equal(t, ReasonMemberRemoved, g.LastError)
	require.Len(t, e.outbox.entries, 1)
	assert.Equal(t, "refresh-1", e.revokedToken(t, 0))
}

func TestRevokeLostAccess_RevokesLostPermission(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	e.access.set(e.userID, "mcpserver:read")
	require.NoError(t, e.svc.RevokeLostAccess(e.ctx(), e.orgID, e.userID))
	g := e.store.grant(e.target())
	assert.Equal(t, ReasonPermissionLost, g.LastError)
	require.Len(t, e.outbox.entries, 1)
}

func TestRevokeLostAccess_WholeOrgRechecksEveryHolder(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	other := Target{Kind: TargetMCPServer, ID: uuid.New()}
	otherUser := uuid.New()
	g2 := e.seedGrant(t, func(g *Grant) { e.moveGrant(t, g, other, otherUser) })
	require.NoError(t, e.svc.RevokeLostAccess(e.ctx(), e.orgID, uuid.Nil))
	assert.Equal(t, StatusOK, e.store.grant(e.target()).Status, "the holder keeps theirs")
	assert.Equal(t, StatusReconnectNeeded, e.store.grant(g2.Target).Status, "a non-member loses theirs")
	assert.Len(t, e.outbox.entries, 1)
}

func TestRevokeLostAccess_OneMemberLeavesOthersAlone(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	other := Target{Kind: TargetMCPServer, ID: uuid.New()}
	otherUser := uuid.New()
	e.seedGrant(t, func(g *Grant) { e.moveGrant(t, g, other, otherUser) })
	require.NoError(t, e.svc.RevokeLostAccess(e.ctx(), e.orgID, e.userID))
	assert.Equal(t, StatusOK, e.store.grant(other).Status, "only the named member's grants are checked")
}

func (e *env) moveGrant(t *testing.T, g *Grant, target Target, userID uuid.UUID) {
	t.Helper()
	g.ID, g.Target, g.ConnectedBy = uuid.New(), target, userID
	var err error
	g.RefreshSealed, err = sealRefresh(e.sealer, e.orgID, g.ID, "refresh-other")
	require.NoError(t, err)
}

func TestBegin_RefusesBadInputsAsErrors(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	for name, mod := range map[string]func(in *BeginInput){
		"no org":        func(in *BeginInput) { in.OrgID = uuid.Nil },
		"no session":    func(in *BeginInput) { in.SessionID = "" },
		"no resource":   func(in *BeginInput) { in.Resource = "" },
		"no permission": func(in *BeginInput) { in.Permission = "" },
	} {
		t.Run(name, func(t *testing.T) {
			in := e.beginInput()
			mod(&in)
			_, err := e.svc.Begin(e.ctx(), in)
			require.Error(t, err)
			assert.False(t, IsExpectedError(err))
		})
	}
}

func TestBegin_AuthorizeURLFailureIsFailed(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.prov.authErr = errors.New("down")
	_, err := e.svc.Begin(e.ctx(), e.beginInput())
	assert.Equal(t, RefusedFailed, refusedReason(t, err))
}

func TestBegin_ScopesLookupFailureIsFailed(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.prov.scopesErr = errors.New("down")
	_, err := e.svc.Begin(e.ctx(), e.beginInput())
	assert.Equal(t, RefusedFailed, refusedReason(t, err))
}

func TestRevoke_EnqueueFailureRollsBack(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	e.outbox.err = errors.New("outbox down")
	err := e.svc.Revoke(e.ctx(), e.target(), ReasonDisconnected)
	require.ErrorIs(t, err, e.outbox.err)
	assert.Zero(t, e.store.saves, "the grant is not ended without its revoke")
}

func TestComplete_DiscardFailureIsLogged(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	state := e.begin(t)
	e.prov.exchangeSet.Scopes = []string{"openid"}
	e.outbox.err = errors.New("outbox down")
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(state))
	assert.Equal(t, RefusedNarrowerScopes, refusedReason(t, err), "the refusal stands")
}

func TestResourceMetadata_FailuresAreFailed(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	in := e.beginInput()
	in.Resource = "ftp://nope"
	_, err := e.svc.Begin(e.ctx(), in)
	assert.Equal(t, RefusedFailed, refusedReason(t, err))

	in.Resource = e.resource
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	in.Resource = srv.URL + "/mcp"
	_, err = e.svc.Begin(e.ctx(), in)
	assert.Equal(t, RefusedFailed, refusedReason(t, err), "a non-200 document")

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("nope")) }))
	t.Cleanup(bad.Close)
	in.Resource = bad.URL + "/mcp"
	_, err = e.svc.Begin(e.ctx(), in)
	assert.Equal(t, RefusedFailed, refusedReason(t, err), "a document that is not JSON")
}

func (e *env) withReleaser(data string) *fakeReleaser {
	r := &fakeReleaser{data: json.RawMessage(data)}
	e.svc.WithReleaser(e.target().Kind, r)
	return r
}

func (e *env) revokePayloadAt(t *testing.T, i int) revokePayload {
	t.Helper()
	var payload revokePayload
	require.NoError(t, json.Unmarshal(e.outbox.entries[i].entry.Payload, &payload))
	return payload
}

func TestSave_ReconnectQueuesPlainRevoke(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	r := e.withReleaser(`{"endpoint":"e1"}`)
	e.seedGrant(t, nil)
	_, err := e.svc.Complete(e.ctx(), testSID, e.userID, e.callback(e.begin(t)))
	require.NoError(t, err)

	require.Len(t, e.outbox.entries, 1)
	assert.Empty(t, e.revokePayloadAt(t, 0).Release)
	assert.Empty(t, r.snapshots)
}

func TestRevoke_QueuesReleaseForKind(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.withReleaser(`{"endpoint":"e1"}`)
	g := e.seedGrant(t, nil)
	require.NoError(t, e.svc.Delete(e.ctx(), e.target()))

	require.Len(t, e.outbox.entries, 1)
	payload := e.revokePayloadAt(t, 0)
	assert.Equal(t, string(TargetMCPServer), payload.Kind)
	assert.Equal(t, g.Resource, payload.Resource)
	assert.Equal(t, g.Scopes, payload.Scopes)
	assert.JSONEq(t, `{"endpoint":"e1"}`, string(payload.Release))
	assert.Equal(t, "refresh-1", e.revokedToken(t, 0), "the payload holds no plain token")
}

func TestRevoke_SnapshotErrorFallsBackToPlainRevoke(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	r := e.withReleaser(`{"endpoint":"e1"}`)
	r.err = errors.New("store down")
	e.seedGrant(t, nil)
	require.NoError(t, e.svc.Revoke(e.ctx(), e.target(), ReasonDisconnected))

	require.Len(t, e.outbox.entries, 1)
	payload := e.revokePayloadAt(t, 0)
	assert.Empty(t, payload.Release)
	assert.Empty(t, payload.Kind)
	assert.Len(t, r.snapshots, 1)
}

func TestRevoke_NilSnapshotIsPlainRevoke(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.withReleaser("")
	e.seedGrant(t, nil)
	require.NoError(t, e.svc.Revoke(e.ctx(), e.target(), ReasonDisconnected))

	require.Len(t, e.outbox.entries, 1)
	assert.Empty(t, e.revokePayloadAt(t, 0).Release)
}

func TestEnd_NoRevokeQueuesNothing(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	r := e.withReleaser(`{"endpoint":"e1"}`)
	e.seedGrant(t, e.nearExpiry)
	e.prov.refreshErr = &oidcrp.Error{Reason: oidcrp.ReasonTokenExchange, OAuthError: "invalid_grant"}

	_, err := e.svc.AccessToken(e.ctx(), e.target(), e.resource)
	assert.Equal(t, ReasonInvalidGrant, reconnectReason(t, err))
	assert.Empty(t, e.outbox.entries)
	assert.Empty(t, r.snapshots)
}
