package oauthgrant

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/altalune-id/oauthrs"
	"github.com/altalune-id/oidcrp"
)

// Config is the OAuth client oauthgrant acts as, and its HTTP clients; boot maps it from the app config.
type Config struct {
	Issuer, ClientID, ClientSecret, RedirectURI string
	// Headroom is how long an access token must still be valid to be handed out without a refresh.
	Headroom time.Duration
	// HTTPClient calls the authorization server.
	HTTPClient *http.Client
	// ResourceClient fetches RFC 9728 documents.
	ResourceClient *http.Client
}

type provider interface {
	Metadata(ctx context.Context) (*oidcrp.Metadata, error)
	AuthCodeURL(ctx context.Context, req oidcrp.AuthRequest) (string, error)
	ExchangeTokens(ctx context.Context, cb oidcrp.Callback, req oidcrp.AuthRequest) (*oidcrp.TokenSet, error)
	Refresh(ctx context.Context, prev oidcrp.TokenSet) (*oidcrp.TokenSet, error)
	Revoke(ctx context.Context, token, hint string) error
	// ScopesSupported returns the discovery document's scopes_supported; nil when the document has none.
	ScopesSupported(ctx context.Context) ([]string, error)
}

type rpProvider struct {
	c      *oidcrp.Client
	issuer string
	http   *http.Client
}

func (p *rpProvider) Metadata(ctx context.Context) (*oidcrp.Metadata, error) {
	return p.c.Keys().Metadata(ctx)
}

func (p *rpProvider) AuthCodeURL(ctx context.Context, req oidcrp.AuthRequest) (string, error) {
	return p.c.AuthCodeURL(ctx, req)
}

func (p *rpProvider) ExchangeTokens(ctx context.Context, cb oidcrp.Callback, req oidcrp.AuthRequest) (*oidcrp.TokenSet, error) {
	return p.c.ExchangeTokens(ctx, cb, req)
}

func (p *rpProvider) Refresh(ctx context.Context, prev oidcrp.TokenSet) (*oidcrp.TokenSet, error) {
	return p.c.Refresh(ctx, prev)
}

func (p *rpProvider) Revoke(ctx context.Context, token, hint string) error {
	return p.c.Revoke(ctx, token, hint)
}

func (p *rpProvider) ScopesSupported(ctx context.Context) ([]string, error) {
	client := p.http
	if client == nil {
		client = http.DefaultClient
	}
	discovery := strings.TrimSuffix(p.issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discovery, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("oauthgrant: scopes_supported request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("oauthgrant: scopes_supported: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oauthgrant: scopes_supported: status %d", resp.StatusCode)
	}
	var doc struct {
		ScopesSupported []string `json:"scopes_supported"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, MaxMetadataBytes)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("oauthgrant: scopes_supported: %w", err)
	}
	return doc.ScopesSupported, nil
}

func providerKey(resource string, scopes []string) string {
	return resource + "\x00" + strings.Join(scopes, " ")
}

func (s *Service) buildProvider(resource string, scopes []string) provider {
	c := oidcrp.New(oidcrp.Config{
		Issuer: s.cfg.Issuer, ClientID: s.cfg.ClientID, ClientSecret: s.cfg.ClientSecret, RedirectURI: s.cfg.RedirectURI,
		Scopes: scopes, Resource: resource, HTTPClient: s.cfg.HTTPClient,
	})
	return &rpProvider{c: c, issuer: s.cfg.Issuer, http: s.cfg.HTTPClient}
}

// NOTE: shortcut: one client per resource and scope set, never pruned; prune if targets reach thousands.
func (s *Service) providerFor(resource string, scopes []string) provider {
	key := providerKey(resource, scopes)
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.providers[key]
	if !ok {
		p = s.newProvider(resource, slices.Clone(scopes))
		s.providers[key] = p
	}
	return p
}

func resourceSchemeAllowed(resource string) bool {
	u, err := url.Parse(resource)
	if err != nil {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "http" && ip != nil && ip.IsLoopback()
}

func (s *Service) resourceClient() *http.Client {
	c := &http.Client{}
	if s.cfg.ResourceClient != nil {
		cp := *s.cfg.ResourceClient
		c = &cp
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

func (s *Service) checkResource(ctx context.Context, resource string) error {
	// SECURITY: RFC 9728 documents are fetched over https only, except on a loopback address.
	if !resourceSchemeAllowed(resource) {
		return refuse(RefusedFailed, fmt.Errorf("resource %q is not https", resource))
	}
	u, err := oauthrs.MetadataURL(resource)
	if err != nil {
		return refuse(RefusedFailed, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, http.NoBody)
	if err != nil {
		return refuse(RefusedFailed, err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.resourceClient().Do(req)
	if err != nil {
		return refuse(RefusedFailed, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return refuse(RefusedFailed, fmt.Errorf("resource metadata status %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxMetadataBytes))
	if err != nil {
		return refuse(RefusedFailed, err)
	}
	doc, err := oauthrs.ParseProtectedResource(body)
	if err != nil {
		return refuse(RefusedFailed, err)
	}
	// SECURITY: RFC 9728 Section 3.3: the document names the resource it was fetched for, and trusts this issuer.
	if doc.Resource != resource {
		return refuse(RefusedResourceMismatch, nil)
	}
	if !slices.Contains(doc.AuthorizationServers, s.cfg.Issuer) &&
		!slices.Contains(doc.AuthorizationServers, strings.TrimSuffix(s.cfg.Issuer, "/")) {
		return refuse(RefusedResourceMismatch, nil)
	}
	return nil
}
