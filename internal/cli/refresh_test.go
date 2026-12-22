package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/altalune-id/oidcrp"
	"github.com/altalune-id/oidcrp/oidcrptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testAppURL    = "https://app.example.test"
	testResource  = testAppURL + "/api"
	testCLIClient = "cli-client"
)

type issuerTraffic struct {
	next      http.RoundTripper
	refreshes atomic.Int32
	delay     time.Duration
	mangle    atomic.Bool
	revokeErr atomic.Bool
}

func (r *issuerTraffic) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/revoke") && r.revokeErr.Load() {
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody, Header: http.Header{}, Request: req}, nil
	}
	refresh := false
	if strings.HasSuffix(req.URL.Path, "/token") && req.Body != nil {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		if q, _ := url.ParseQuery(string(body)); q.Get("grant_type") == "refresh_token" {
			refresh = true
			r.refreshes.Add(1)
			time.Sleep(r.delay)
		}
	}
	resp, err := r.next.RoundTrip(req)
	if err != nil || !refresh || !r.mangle.Load() || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	_ = resp.Body.Close()
	out["token_type"] = "mac"
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(b))
	resp.ContentLength = int64(len(b))
	return resp, nil
}

type tokenFixture struct {
	idp     *oidcrptest.IDP
	traffic *issuerTraffic
	client  *http.Client
	store   profileStore
}

func newTokenFixture(t *testing.T) *tokenFixture {
	t.Helper()
	idp := oidcrptest.New(t)
	traffic := &issuerTraffic{next: idp.Client().Transport}
	return &tokenFixture{
		idp: idp, traffic: traffic, client: &http.Client{Transport: traffic},
		store: profileStore{path: filepath.Join(t.TempDir(), "session.json")},
	}
}

func (f *tokenFixture) tokenProfile(t *testing.T) profile {
	t.Helper()
	rp := oidcrp.New(oidcrp.Config{
		Issuer: f.idp.Issuer(), ClientID: testCLIClient, RedirectURI: "http://127.0.0.1/callback",
		Scopes: []string{"openid", "offline_access"}, Resource: testResource, HTTPClient: f.client,
	})
	set, err := rp.RunLoopback(t.Context(), oidcrp.LoopbackConfig{Open: func(ctx context.Context, authURL string) error {
		u, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		redirect, err := url.Parse(u.Query().Get("redirect_uri"))
		if err != nil {
			return err
		}
		redirect.RawQuery = f.idp.Authorize(authURL).Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, redirect.String(), http.NoBody)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}})
	require.NoError(t, err)
	return profile{
		URL: testAppURL, ExpiresAt: set.ExpiresAt, Principal: principalView{Email: "ana@gmail.com"},
		Token: &profileToken{
			Issuer: f.idp.Issuer(), ClientID: testCLIClient, Resource: testResource,
			Access: set.AccessToken, Refresh: set.RefreshToken, Scopes: set.Scopes,
		},
	}
}

func (f *tokenFixture) signedIn(t *testing.T, name string) profile {
	t.Helper()
	p := f.tokenProfile(t)
	f.put(t, name, p)
	return p
}

func (f *tokenFixture) put(t *testing.T, name string, p profile) {
	t.Helper()
	require.NoError(t, f.store.edit(t.Context(), func(m map[string]profile) (bool, error) {
		m[name] = p
		return true, nil
	}))
}

func (f *tokenFixture) profile(t *testing.T, name string) profile {
	t.Helper()
	p, err := f.store.load(name)
	require.NoError(t, err)
	require.NotNil(t, p)
	return *p
}

func (f *tokenFixture) source(name string, now func() time.Time) tokenSource {
	return tokenSource{store: f.store, name: name, httpClient: f.client, now: now}
}

func (f *tokenFixture) expire(t *testing.T, name string) {
	t.Helper()
	p := f.profile(t, name)
	p.ExpiresAt = time.Now().Add(-time.Minute)
	f.put(t, name, p)
}

func TestTokenSource_UsesAFreshTokenWithoutRefreshing(t *testing.T) {
	f := newTokenFixture(t)
	p := f.signedIn(t, "prod")

	got, err := f.source("prod", time.Now).accessToken(t.Context(), testAppURL+"/")
	require.NoError(t, err)
	assert.Equal(t, p.Token.Access, got)
	assert.Zero(t, f.traffic.refreshes.Load())
}

func TestTokenSource_RefreshesWithinTheSkewAndRotates(t *testing.T) {
	f := newTokenFixture(t)
	p := f.signedIn(t, "prod")

	early := func() time.Time { return p.ExpiresAt.Add(-2 * refreshSkew) }
	_, err := f.source("prod", early).accessToken(t.Context(), testAppURL)
	require.NoError(t, err)
	require.Zero(t, f.traffic.refreshes.Load())

	late := func() time.Time { return p.ExpiresAt.Add(-refreshSkew / 2) }
	got, err := f.source("prod", late).accessToken(t.Context(), testAppURL)
	require.NoError(t, err)
	after := f.profile(t, "prod")
	assert.EqualValues(t, 1, f.traffic.refreshes.Load())
	assert.NotEqual(t, p.Token.Access, got)
	assert.Equal(t, after.Token.Access, got)
	assert.NotEqual(t, p.Token.Refresh, after.Token.Refresh, "the rotated refresh token replaces the spent one")
	assert.NotEmpty(t, after.Token.Refresh)
	assert.Equal(t, testResource, f.idp.Resources().Refresh, "RFC 8707: refresh sends resource")
}

func TestTokenSource_ConcurrentRefreshersShareOneRefresh(t *testing.T) {
	f := newTokenFixture(t)
	f.signedIn(t, "prod")
	f.expire(t, "prod")
	f.traffic.delay = 200 * time.Millisecond

	const n = 2
	var wg sync.WaitGroup
	got := make([]string, n)
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			store := profileStore{path: f.store.path}
			src := tokenSource{store: store, name: "prod", httpClient: f.client, now: time.Now}
			got[i], errs[i] = src.accessToken(context.Background(), testAppURL)
		})
	}
	wg.Wait()
	for i := range n {
		require.NoError(t, errs[i], "a second refresh of the spent token would revoke the grant")
	}
	assert.EqualValues(t, 1, f.traffic.refreshes.Load(), "exactly one refresh under the session file lock")
	assert.Equal(t, got[0], got[1])
}

func TestTokenSource_InvalidGrantClearsTheTokenAndKeepsTheURL(t *testing.T) {
	f := newTokenFixture(t)
	p := f.signedIn(t, "prod")
	p.Token.Refresh = "spent"
	p.ExpiresAt = time.Now().Add(-time.Minute)
	f.put(t, "prod", p)

	_, err := f.source("prod", time.Now).accessToken(t.Context(), testAppURL)
	require.True(t, IsSessionExpiredError(err), "%v", err)
	assert.Error(t, errors.Unwrap(err), "the issuer's answer rides along")
	after := f.profile(t, "prod")
	assert.Nil(t, after.Token)
	assert.Equal(t, testAppURL, after.URL)
	_, err = f.source("prod", time.Now).accessToken(t.Context(), testAppURL)
	assert.True(t, IsSessionExpiredError(err), "an expired profile keeps answering SessionExpiredError: %v", err)
}

func TestTokenSource_IssuerOutageKeepsTheTokens(t *testing.T) {
	f := newTokenFixture(t)
	f.signedIn(t, "prod")
	f.expire(t, "prod")
	before := f.profile(t, "prod")
	f.idp.TokenStatus = http.StatusServiceUnavailable

	_, err := f.source("prod", time.Now).accessToken(t.Context(), testAppURL)
	require.Error(t, err)
	assert.False(t, IsSessionExpiredError(err), "an outage signs no one out")
	after := f.profile(t, "prod")
	require.NotNil(t, after.Token)
	assert.Equal(t, before.Token.Refresh, after.Token.Refresh)
}

func TestTokenSource_KeepsARotatedTokenFromAFailedRefresh(t *testing.T) {
	f := newTokenFixture(t)
	f.signedIn(t, "prod")
	f.expire(t, "prod")
	before := f.profile(t, "prod")
	f.traffic.mangle.Store(true)

	_, err := f.source("prod", time.Now).accessToken(t.Context(), testAppURL)
	require.Error(t, err, "a token response with a non-Bearer type must fail")
	mid := f.profile(t, "prod")
	require.NotNil(t, mid.Token)
	assert.NotEqual(t, before.Token.Refresh, mid.Token.Refresh, "RFC 9700 Section 4.14.2: store the rotated refresh token")

	f.traffic.mangle.Store(false)
	_, err = f.source("prod", time.Now).accessToken(t.Context(), testAppURL)
	require.NoError(t, err, "the stored rotated token still refreshes")
}

func TestTokenSource_SendsAProfileOnlyToItsOwnServer(t *testing.T) {
	f := newTokenFixture(t)
	f.signedIn(t, "prod")

	_, err := f.source("prod", time.Now).accessToken(t.Context(), "https://other.example")
	assert.True(t, IsProfileHostMismatchError(err), "%v", err)
}

func TestTokenSource_InterruptDuringRefreshKeepsTheRotatedToken(t *testing.T) {
	f := newTokenFixture(t)
	f.signedIn(t, "prod")
	f.expire(t, "prod")
	before := f.profile(t, "prod")
	f.traffic.delay = 200 * time.Millisecond

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, cancel)
	_, err := f.source("prod", time.Now).accessToken(ctx, testAppURL)
	require.NoError(t, err, "a refresh already sent must finish and be stored")
	assert.NotEqual(t, before.Token.Refresh, f.profile(t, "prod").Token.Refresh)
}

func TestTokenSource_NoExpiryAndNoRefreshTokenIsUsable(t *testing.T) {
	s := tokenSource{now: time.Now}
	assert.True(t, s.fresh(profile{Token: &profileToken{Access: "at"}}))
	assert.False(t, s.fresh(profile{Token: &profileToken{Access: "at", Refresh: "rt"}}))
}

func TestResolveCredential_URLWithoutCredentialIsExpired(t *testing.T) {
	clearCLIEnv(t)
	p := &profile{URL: "http://a"}
	got, err := resolveCredential(profileRoot(t, nil, "y"), "http://a", p, time.Now(), tokenSource{})
	require.True(t, IsSessionExpiredError(err), "%v", err)
	assert.Empty(t, got)
}
