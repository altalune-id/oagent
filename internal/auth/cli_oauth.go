package auth

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/altalune-id/oauthrs"
	"github.com/altalune-id/oidcrp"
	"github.com/spf13/cobra"

	"altalune.id/oagent/internal/apiclient"
	"altalune.id/oagent/internal/kernel/tokens"
)

const (
	apiPath        = "/api"
	cliRedirectURI = "http://127.0.0.1/callback"
)

//nolint:gochecknoglobals // test seam.
var loopbackTimeout = 5 * time.Minute

//nolint:gochecknoglobals // test seam.
var issuerHTTPClient = OAuthHTTPClient

type apiMetadata struct {
	issuer   string
	clientID string
	scopes   []string
}

func fetchAPIMetadata(ctx context.Context, client *http.Client, resource string) (apiMetadata, error) {
	metaURL, err := oauthrs.MetadataURL(resource)
	if err != nil {
		return apiMetadata{}, &ResourceMetadataError{URL: resource, Reason: "not a resource identifier", Err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaURL, http.NoBody)
	if err != nil {
		return apiMetadata{}, &ResourceMetadataError{URL: metaURL, Reason: "build the request", Err: err}
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req) //nolint:gosec // G704: the operator chose the URL.
	if err != nil {
		return apiMetadata{}, &ResourceMetadataError{URL: metaURL, Reason: "fetch the RFC 9728 document", Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return apiMetadata{}, nil
	default:
		return apiMetadata{}, &ResourceMetadataError{URL: metaURL, Reason: "answered " + resp.Status}
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return apiMetadata{}, &ResourceMetadataError{URL: metaURL, Reason: "read the RFC 9728 document", Err: err}
	}
	pr, err := oauthrs.ParseProtectedResource(body)
	if err != nil {
		return apiMetadata{}, &ResourceMetadataError{URL: metaURL, Reason: "not an RFC 9728 document", Err: err}
	}
	if pr.Resource != resource {
		reason := fmt.Sprintf("names resource %q, not %q (RFC 9728 Section 3.3)", pr.Resource, resource)
		return apiMetadata{}, &ResourceMetadataError{URL: metaURL, Reason: reason}
	}
	if len(pr.AuthorizationServers) != 1 {
		reason := fmt.Sprintf("names %d authorization servers, want exactly one", len(pr.AuthorizationServers))
		return apiMetadata{}, &ResourceMetadataError{URL: metaURL, Reason: reason}
	}
	clientID, ok := pr.Extra[tokens.CLIClientIDMember].(string)
	if !ok && pr.Extra[tokens.CLIClientIDMember] != nil {
		return apiMetadata{}, &ResourceMetadataError{URL: metaURL, Reason: tokens.CLIClientIDMember + " is not a string"}
	}
	return apiMetadata{issuer: pr.AuthorizationServers[0], clientID: clientID, scopes: pr.ScopesSupported}, nil
}

// SECURITY: the issuer and client id come from the server's own RFC 9728 document, and the token is bound to its API (RFC 8707).
func browserLogin(
	cmd *cobra.Command, profiles CLIProfiles, credClientFn CredentialClientFn, open BrowserFn, name, base string, meta apiMetadata,
) error {
	if err := checkServerURL(base); err != nil {
		return err
	}
	if err := checkIssuerURL(meta.issuer, base); err != nil {
		return err
	}
	resource := base + apiPath
	rp := oidcrp.New(oidcrp.Config{
		Issuer: meta.issuer, ClientID: meta.clientID, RedirectURI: cliRedirectURI, Scopes: cliScopes(meta.scopes),
		Resource: resource, HTTPClient: issuerHTTPClient(),
	})
	errOut := cmd.ErrOrStderr()
	_, _ = fmt.Fprintf(errOut, "Signing in through %s\n", meta.issuer)
	ctx, cancel := context.WithTimeout(cmd.Context(), loopbackTimeout)
	defer cancel()
	set, err := rp.RunLoopback(ctx, oidcrp.LoopbackConfig{
		Port:   0,
		Prompt: "select_account",
		Open: func(ctx context.Context, authURL string) error {
			_, _ = fmt.Fprintf(errOut, "Open this URL to sign in:\n  %s\n", authURL)
			if err := open(ctx, authURL); err != nil {
				_, _ = fmt.Fprintln(errOut, "Could not open a browser; open the URL above.")
			}
			return nil
		},
	})
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) && cmd.Context().Err() == nil {
			return &LoginTimeoutError{}
		}
		return fmt.Errorf("login: browser sign-in: %w", err)
	}
	if set.RefreshToken == "" {
		_, _ = fmt.Fprintln(errOut, "warn: the issuer sent no refresh token (the CLI client needs refresh tokens on);",
			"sign in again when the access token expires")
	}
	var principal CLIPrincipal
	if set.IDToken != nil {
		principal = CLIPrincipal{Email: set.IDToken.Email, Name: set.IDToken.Name}
	}
	p, err := whoamiWithSession(cmd, credClientFn, base, apiclient.Credential{Token: set.AccessToken})
	switch {
	case connect.CodeOf(err) == connect.CodeUnauthenticated:
		if set.RefreshToken != "" {
			_ = rp.Revoke(context.WithoutCancel(cmd.Context()), set.RefreshToken, "refresh_token")
		}
		return &UserNotProvisionedError{URL: base}
	case err != nil:
		_, _ = fmt.Fprintln(errOut, "warn: signed in, but whoami failed:", err)
	default:
		principal = p
	}
	if err := profiles.Save(cmd, CLISession{
		URL: base, ExpiresAt: set.ExpiresAt, Principal: principal,
		Token: &CLIToken{
			Issuer: meta.issuer, ClientID: meta.clientID, Resource: resource,
			Access: set.AccessToken, Refresh: set.RefreshToken, Scopes: set.Scopes,
		},
	}); err != nil {
		return fmt.Errorf("login: persist session: %w", err)
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Signed in to %s as %s (profile %s)\n", base, cmp.Or(principal.Email, principal.UserID), name)
	return nil
}

// SECURITY: RFC 8252 Section 8.3 and RFC 9700 Section 2.6: tokens travel over https, except to a loopback host.
func checkServerURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return &MalformedURLError{URL: raw}
	}
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return &InsecureURLError{URL: raw}
	}
	return nil
}

// SECURITY: a plain-http issuer is accepted only on a loopback IP literal, and only for a server that is itself on loopback.
func checkIssuerURL(issuer, base string) error {
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" {
		return &InsecureURLError{URL: issuer}
	}
	if u.Scheme == "https" {
		return nil
	}
	b, err := url.Parse(base)
	if u.Scheme == "http" && isLoopbackIP(u.Hostname()) && err == nil && isLoopbackHost(b.Hostname()) {
		return nil
	}
	return &InsecureURLError{URL: issuer}
}

func isLoopbackHost(host string) bool {
	return host == "localhost" || isLoopbackIP(host)
}

func isLoopbackIP(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// NOTE: the issuer narrows the API scopes to the CLI client's grant (RFC 6749 Section 3.3); offline_access asks for a refresh token.
func cliScopes(supported []string) []string {
	out := []string{"openid", "offline_access"}
	for _, s := range supported {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
