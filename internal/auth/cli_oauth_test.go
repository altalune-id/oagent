package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/altalune-id/oidcrp/oidcrptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/auth"
	"altalune.id/oagent/internal/cli"
)

const metadataPath = "/.well-known/oauth-protected-resource/api"

type appServer struct {
	*httptest.Server
	metadataHits atomic.Int32
}

func newAppServer(t *testing.T, doc func(base string) (int, any)) *appServer {
	t.Helper()
	s := &appServer{}
	mux := http.NewServeMux()
	mux.HandleFunc(metadataPath, func(w http.ResponseWriter, r *http.Request) {
		s.metadataHits.Add(1)
		status, body := doc("http://" + r.Host)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if raw, ok := body.(string); ok {
			_, _ = w.Write([]byte(raw))
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	})
	mux.HandleFunc("/login", loginOK)
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func cliDoc(issuer string, extra map[string]any) func(string) (int, any) {
	return func(base string) (int, any) {
		doc := map[string]any{
			"resource": base + "/api", "authorization_servers": []string{issuer}, "scopes_supported": []string{"agent:read"},
			"cli_client_id": "cli-client",
		}
		for k, v := range extra {
			if v == nil {
				delete(doc, k)
				continue
			}
			doc[k] = v
		}
		return http.StatusOK, doc
	}
}

func trustIDP(t *testing.T, idp *oidcrptest.IDP) {
	t.Helper()
	t.Cleanup(auth.SetIssuerHTTPClientForTest(idp.Client()))
}

func driveIDP(t *testing.T, idp *oidcrptest.IDP, seen *url.Values) auth.BrowserFn {
	t.Helper()
	return func(ctx context.Context, authURL string) error {
		u, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		*seen = u.Query()
		redirect, err := url.Parse(u.Query().Get("redirect_uri"))
		if err != nil {
			return err
		}
		redirect.RawQuery = idp.Authorize(authURL).Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, redirect.String(), http.NoBody)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		return errors.New("no browser in tests")
	}
}

func TestBrowserLogin_SignsInThroughTheIssuerForTheAPI(t *testing.T) {
	idp := oidcrptest.New(t)
	trustIDP(t, idp)
	app := newAppServer(t, cliDoc(idp.Issuer(), nil))
	profiles := &memProfiles{url: app.URL + "/"}
	h := newAuthHarness(profiles)
	var seen url.Values
	h.open = driveIDP(t, idp, &seen)

	out, errOut, err := h.run(t, "", "login")
	require.NoError(t, err)

	resource := app.URL + "/api"
	assert.Equal(t, "cli-client", seen.Get("client_id"))
	assert.Equal(t, "S256", seen.Get("code_challenge_method"))
	assert.NotEmpty(t, seen.Get("code_challenge"))
	assert.NotEmpty(t, seen.Get("state"))
	assert.Equal(t, resource, seen.Get("resource"))
	assert.Contains(t, strings.Fields(seen.Get("scope")), "offline_access")
	assert.Contains(t, strings.Fields(seen.Get("scope")), "agent:read")
	redirect, err := url.Parse(seen.Get("redirect_uri"))
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1", redirect.Hostname())
	assert.NotEmpty(t, redirect.Port())
	assert.Equal(t, "/callback", redirect.Path)
	assert.Equal(t, resource, idp.Resources().Code, "the token request carries the resource too")

	require.NotNil(t, profiles.s)
	assert.Equal(t, app.URL, profiles.s.URL)
	assert.Empty(t, profiles.s.Session)
	require.NotNil(t, profiles.s.Token)
	assert.Equal(t, idp.Issuer(), profiles.s.Token.Issuer)
	assert.Equal(t, "cli-client", profiles.s.Token.ClientID)
	assert.Equal(t, resource, profiles.s.Token.Resource)
	assert.NotEmpty(t, profiles.s.Token.Refresh)
	assert.Equal(t, profiles.s.Token.Access, h.cred.Token)
	assert.Equal(t, "ada@example.com", profiles.s.Principal.Email)

	assert.Equal(t, "Signed in to "+app.URL+" as ada@example.com (profile dev)\n", out)
	assert.Contains(t, errOut, "Signing in through "+idp.Issuer())
	assert.Contains(t, errOut, "Open this URL to sign in:")
	assert.Contains(t, errOut, "Could not open a browser; open the URL above.")
	assert.NotContains(t, out+errOut, profiles.s.Token.Access)
	assert.NotContains(t, out+errOut, profiles.s.Token.Refresh)
}

func TestBrowserLogin_UnknownPersonIsRevokedAndSavesNothing(t *testing.T) {
	idp := oidcrptest.New(t)
	trustIDP(t, idp)
	app := newAppServer(t, cliDoc(idp.Issuer(), nil))
	profiles := &memProfiles{url: app.URL}
	h := newAuthHarness(profiles)
	h.client.err = connect.NewError(connect.CodeUnauthenticated, errors.New("no account"))
	var seen url.Values
	h.open = driveIDP(t, idp, &seen)

	_, _, err := h.run(t, "", "login")

	require.Error(t, err)
	assert.True(t, auth.IsUserNotProvisionedError(err))
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperror.CodeUnauthenticated, ae.Code())
	assert.Equal(t, cli.ExitUnauth, cli.ExitCodeFor(err))
	assert.Equal(t, 1, idp.Revocations())
	assert.Zero(t, profiles.saved)
	assert.Nil(t, profiles.s)
}

func TestFetchAPIMetadata_RequiresTheExactResourceAndOneIssuer(t *testing.T) {
	idp := oidcrptest.New(t)
	tests := []struct {
		name string
		doc  func(string) (int, any)
		want string
	}{
		{name: "other status", doc: func(string) (int, any) { return http.StatusInternalServerError, "x" }, want: "answered 500"},
		{name: "not RFC 9728 JSON", doc: func(string) (int, any) { return http.StatusOK, "not json" }, want: "not an RFC 9728 document"},
		{name: "resource is not the API URL", doc: cliDoc(idp.Issuer(), map[string]any{"resource": "https://other.example.test/api"}), want: "RFC 9728 Section 3.3"},
		{name: "override-style resource", doc: func(base string) (int, any) {
			_, doc := cliDoc(idp.Issuer(), map[string]any{"resource": base + "/override"})(base)
			return http.StatusOK, doc
		}, want: "RFC 9728 Section 3.3"},
		{name: "two issuers", doc: cliDoc(idp.Issuer(), map[string]any{"authorization_servers": []string{idp.Issuer(), "https://b.example.test"}}), want: "want exactly one"},
		{name: "no issuer", doc: cliDoc(idp.Issuer(), map[string]any{"authorization_servers": []string{}}), want: "want exactly one"},
		{name: "client id is not a string", doc: cliDoc(idp.Issuer(), map[string]any{"cli_client_id": 7}), want: "cli_client_id is not a string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newAppServer(t, tt.doc)
			profiles := &memProfiles{url: app.URL}

			_, _, err := newAuthHarness(profiles).run(t, "", "login")

			require.Error(t, err)
			assert.True(t, auth.IsResourceMetadataError(err), "%v", err)
			assert.Contains(t, err.Error(), tt.want)
			assert.Equal(t, cli.ExitGeneral, cli.ExitCodeFor(err))
			assert.Zero(t, profiles.saved)
		})
	}

	t.Run("transport error", func(t *testing.T) {
		app := newAppServer(t, cliDoc(idp.Issuer(), nil))
		app.Close()
		_, _, err := newAuthHarness(&memProfiles{url: app.URL}).run(t, "", "login")
		assert.True(t, auth.IsResourceMetadataError(err), "%v", err)
	})
}

func TestLogin_PicksBrowserOnlyWhenTheServerNamesACLIClient(t *testing.T) {
	idp := oidcrptest.New(t)
	trustIDP(t, idp)
	restore := auth.SetLoopbackTimeoutForTest(50 * time.Millisecond)
	t.Cleanup(restore)
	tests := []struct {
		name        string
		doc         func(string) (int, any)
		args        []string
		wantBrowser bool
		wantFetch   bool
	}{
		{name: "404 asks for a password", doc: func(string) (int, any) { return http.StatusNotFound, "" }, args: []string{"login"}, wantFetch: true},
		{name: "no client asks for a password", doc: cliDoc(idp.Issuer(), map[string]any{"cli_client_id": nil}), args: []string{"login"}, wantFetch: true},
		{name: "a client opens the browser", doc: cliDoc(idp.Issuer(), nil), args: []string{"login"}, wantBrowser: true, wantFetch: true},
		{name: "--email skips the fetch", doc: cliDoc(idp.Issuer(), nil), args: []string{"login", "--email", "ada@example.com"}},
		{name: "--password-stdin skips the fetch", doc: cliDoc(idp.Issuer(), nil), args: []string{"login", "--password-stdin"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newAppServer(t, tt.doc)
			profiles := &memProfiles{url: app.URL}
			h := newAuthHarness(profiles)
			var opened atomic.Bool
			h.open = func(context.Context, string) error {
				opened.Store(true)
				return nil
			}

			_, errOut, err := h.run(t, "ada@example.com\npw\n", tt.args...)

			assert.Equal(t, tt.wantBrowser, opened.Load())
			assert.Equal(t, tt.wantFetch, app.metadataHits.Load() > 0)
			if tt.wantBrowser {
				assert.True(t, auth.IsLoginTimeoutError(err), "%v", err)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, profiles.s)
			assert.Equal(t, "signed-sid", profiles.s.Session)
			assert.Nil(t, profiles.s.Token)
			assert.NotContains(t, errOut, "Signing in through")
		})
	}
}

func TestCheckServerURL(t *testing.T) {
	for raw, want := range map[string]func(error) bool{
		"https://app.example.com":         func(err error) bool { return err == nil },
		"http://localhost:8080":           func(err error) bool { return err == nil },
		"http://127.0.0.1:8080/base":      func(err error) bool { return err == nil },
		"http://app.example.com":          auth.IsInsecureURLError,
		"https://user:pw@app.example.com": auth.IsMalformedURLError,
		"https://app.example.com?x=1":     auth.IsMalformedURLError,
		"https://app.example.com#frag":    auth.IsMalformedURLError,
		"https://app.example.com?":        auth.IsMalformedURLError,
		"ftp://app.example.com":           auth.IsMalformedURLError,
		"app.example.com":                 auth.IsMalformedURLError,
	} {
		assert.True(t, want(auth.CheckServerURL(raw)), "checkServerURL(%q) = %v", raw, auth.CheckServerURL(raw))
	}
	assert.True(t, auth.IsInsecureURLError(auth.CheckIssuerURL("http://127.0.0.1:9000", "https://app.example.com")))
	assert.NoError(t, auth.CheckIssuerURL("http://127.0.0.1:9000", "http://localhost:8080"))
}

func TestBrowserLogin_RefusesAPlainHTTPIssuer(t *testing.T) {
	app := newAppServer(t, cliDoc("http://issuer.example.test", nil))
	profiles := &memProfiles{url: app.URL}
	h := newAuthHarness(profiles)
	var opened atomic.Bool
	h.open = func(context.Context, string) error {
		opened.Store(true)
		return nil
	}

	_, _, err := h.run(t, "", "login")

	assert.True(t, auth.IsInsecureURLError(err), "%v", err)
	assert.False(t, opened.Load())
	assert.Zero(t, profiles.saved)
}

func TestBrowserLogin_TimeoutExitsNonZero(t *testing.T) {
	idp := oidcrptest.New(t)
	trustIDP(t, idp)
	app := newAppServer(t, cliDoc(idp.Issuer(), nil))
	restore := auth.SetLoopbackTimeoutForTest(50 * time.Millisecond)
	t.Cleanup(restore)
	profiles := &memProfiles{url: app.URL}
	h := newAuthHarness(profiles)
	h.open = func(context.Context, string) error { return nil }

	_, _, err := h.run(t, "", "login")

	require.Error(t, err)
	assert.True(t, auth.IsLoginTimeoutError(err), "%v", err)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, cli.ExitGeneral, cli.ExitCodeFor(err))
	assert.Zero(t, profiles.saved)
}
