package oauthgrant

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/altalune-id/oauthrs"
	"github.com/altalune-id/oidcrp"
	"github.com/altalune-id/oidcrp/oidcrptest"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/outbox"
)

func realConfig(idp *oidcrptest.IDP) Config {
	return Config{
		Issuer: idp.Issuer(), ClientID: testClientID, ClientSecret: "secret",
		RedirectURI: "https://oagent.example.com" + CallbackPath, Headroom: 5 * time.Minute, HTTPClient: idp.Client(),
	}
}

func realSealedEntry(t *testing.T, idp *oidcrptest.IDP) (*Service, outbox.Entry, string) {
	t.Helper()
	cfg := realConfig(idp)
	rp := oidcrp.New(oidcrp.Config{
		Issuer: cfg.Issuer, ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, RedirectURI: cfg.RedirectURI,
		Scopes: []string{"openid", "offline_access"}, HTTPClient: cfg.HTTPClient,
	})
	req, err := oidcrp.NewAuthRequest("", "")
	require.NoError(t, err)
	authURL, err := rp.AuthCodeURL(t.Context(), req)
	require.NoError(t, err)
	set, err := rp.ExchangeTokens(t.Context(), oidcrp.ParseCallback(idp.Authorize(authURL)), req)
	require.NoError(t, err)

	enq := &fakeEnqueuer{}
	svc := NewService(newMemStore(), fakeUOW{}, nil, cfg).WithSealer(testSealer(t)).WithOutbox(enq)
	require.NoError(t, svc.queueRevoke(t.Context(), uuid.New(), uuid.New(), cfg.Issuer, set.RefreshToken, nil))
	require.Len(t, enq.entries, 1)
	return svc, enq.entries[0].entry, set.RefreshToken
}

func TestRevokeDeliverer_RevokesAtIssuer(t *testing.T) {
	idp := oidcrptest.New(t)
	svc, entry, refresh := realSealedEntry(t, idp)

	require.NoError(t, svc.RevokeDeliverer().Deliver(t.Context(), entry))

	assert.Equal(t, 1, idp.Revocations())
	rp := oidcrp.New(oidcrp.Config{
		Issuer: idp.Issuer(), ClientID: testClientID, ClientSecret: "secret", HTTPClient: idp.Client(),
	})
	_, err := rp.Refresh(t.Context(), oidcrp.TokenSet{RefreshToken: refresh})
	assert.Equal(t, "invalid_grant", oidcrp.OAuthErrorOf(err))
}

func TestRevokeDeliverer_DropsOtherIssuer(t *testing.T) {
	idp := oidcrptest.New(t)
	svc, entry, _ := realSealedEntry(t, idp)
	var payload revokePayload
	require.NoError(t, json.Unmarshal(entry.Payload, &payload))
	payload.Issuer = "https://other.example.com"
	entry.Payload, _ = json.Marshal(payload)

	require.NoError(t, svc.RevokeDeliverer().Deliver(t.Context(), entry))
	assert.Zero(t, idp.Revocations())
}

func TestRevokeDeliverer_DropsBadEntries(t *testing.T) {
	idp := oidcrptest.New(t)
	svc, entry, _ := realSealedEntry(t, idp)
	cases := map[string]func(e *outbox.Entry){
		"not json":              func(e *outbox.Entry) { e.Payload = []byte("{") },
		"token not base64":      func(e *outbox.Entry) { e.Payload, _ = json.Marshal(revokePayload{Issuer: idp.Issuer(), Token: "!!"}) },
		"other entry id":        func(e *outbox.Entry) { e.ID = uuid.New() },
		"other org":             func(e *outbox.Entry) { e.OrgID = uuid.New() },
		"token not decryptable": func(e *outbox.Entry) { e.Payload, _ = json.Marshal(revokePayload{Issuer: idp.Issuer(), Token: "AAAA"}) },
	}
	for name, mod := range cases {
		t.Run(name, func(t *testing.T) {
			bad := entry
			mod(&bad)
			require.NoError(t, svc.RevokeDeliverer().Deliver(t.Context(), bad))
			assert.Zero(t, idp.Revocations())
		})
	}
}

func TestRevokeDeliverer_ReturnsRevokeFailureForRetry(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.seedGrant(t, nil)
	require.NoError(t, e.svc.Revoke(e.ctx(), e.target(), ReasonDisconnected))
	e.prov.revokeErr = errors.New("issuer down")

	err := e.svc.RevokeDeliverer().Deliver(context.Background(), e.outbox.entries[0].entry)

	require.ErrorIs(t, err, e.prov.revokeErr)
	assert.Equal(t, []string{"refresh-1"}, e.prov.revoked)
}

func releaseEntry(t *testing.T, e *env) outbox.Entry {
	t.Helper()
	e.withReleaser(`{"endpoint":"e1"}`)
	e.seedGrant(t, nil)
	require.NoError(t, e.svc.Delete(e.ctx(), e.target()))
	require.Len(t, e.outbox.entries, 1)
	return e.outbox.entries[0].entry
}

func TestRevokeDeliverer_ReleasesThenRevokes(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	entry := releaseEntry(t, e)
	r := e.svc.releasers[TargetMCPServer].(*fakeReleaser)
	e.prov.refreshSet = &oidcrp.TokenSet{AccessToken: "access-2", RefreshToken: "refresh-2"}

	require.NoError(t, e.svc.RevokeDeliverer().Deliver(context.Background(), entry))

	assert.Equal(t, 1, e.prov.refreshCalls)
	assert.Equal(t, "refresh-1", e.prov.refreshPrev.RefreshToken)
	require.Len(t, r.releases, 1)
	assert.JSONEq(t, `{"endpoint":"e1"}`, string(r.releases[0].data))
	assert.Equal(t, "access-2", r.releases[0].token)
	assert.Equal(t, []string{"refresh-2"}, e.prov.revoked)
}

func TestRevokeDeliverer_ReleaseFailureStillRevokes(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	entry := releaseEntry(t, e)
	r := e.svc.releasers[TargetMCPServer].(*fakeReleaser)
	r.err = errors.New("gopenwa down")
	e.prov.refreshSet = &oidcrp.TokenSet{AccessToken: "access-2", RefreshToken: "refresh-2"}

	require.NoError(t, e.svc.RevokeDeliverer().Deliver(context.Background(), entry))

	assert.Len(t, r.releases, 1)
	assert.Equal(t, []string{"refresh-2"}, e.prov.revoked)
}

func TestRevokeDeliverer_InvalidGrantEndsJob(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	entry := releaseEntry(t, e)
	r := e.svc.releasers[TargetMCPServer].(*fakeReleaser)
	e.prov.refreshErr = &oidcrp.Error{Reason: oidcrp.ReasonTokenExchange, OAuthError: "invalid_grant"}

	require.NoError(t, e.svc.RevokeDeliverer().Deliver(context.Background(), entry))

	assert.Empty(t, r.releases)
	assert.Empty(t, e.prov.revoked)
}

func TestRevokeDeliverer_RefreshFailureRetries(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	entry := releaseEntry(t, e)
	r := e.svc.releasers[TargetMCPServer].(*fakeReleaser)
	e.prov.refreshErr = &oidcrp.Error{Reason: oidcrp.ReasonTimeout}

	require.Error(t, e.svc.RevokeDeliverer().Deliver(context.Background(), entry))

	assert.Empty(t, r.releases)
	assert.Empty(t, e.prov.revoked)
}

func TestRevokeDeliverer_RotatedWithErrorSkipsRelease(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	entry := releaseEntry(t, e)
	r := e.svc.releasers[TargetMCPServer].(*fakeReleaser)
	e.prov.refreshSet = &oidcrp.TokenSet{RefreshToken: "refresh-2"}
	e.prov.refreshErr = &oidcrp.Error{Reason: oidcrp.ReasonTokenExchange, Err: errors.New("no access_token")}

	require.NoError(t, e.svc.RevokeDeliverer().Deliver(context.Background(), entry))

	assert.Empty(t, r.releases)
	assert.Equal(t, []string{"refresh-2"}, e.prov.revoked)
}

func TestRevokeDeliverer_OldPayloadStillRevokes(t *testing.T) {
	e := newEnv(t, oauthrs.ProtectedResource{})
	e.withReleaser(`{"endpoint":"e1"}`)
	require.NoError(t, e.svc.queueRevoke(e.ctx(), e.orgID, e.projectID, testIssuer, "refresh-1", nil))
	entry := e.outbox.entries[0].entry
	entry.Payload, _ = json.Marshal(map[string]string{"issuer": testIssuer, "token": e.revokePayloadAt(t, 0).Token})

	require.NoError(t, e.svc.RevokeDeliverer().Deliver(context.Background(), entry))

	assert.Zero(t, e.prov.refreshCalls)
	assert.Equal(t, []string{"refresh-1"}, e.prov.revoked)
}
