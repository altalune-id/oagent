package boot

import (
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/altalune-id/oidcrp"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/config"
	"altalune.id/oagent/gen/go/knowledge/v1/knowledgev1connect"
	"altalune.id/oagent/gen/go/knowledge/v1/knowledgev1mcp"
	"altalune.id/oagent/gen/go/mcpserver/v1/mcpserverv1connect"
	"altalune.id/oagent/gen/go/mcpserver/v1/mcpserverv1mcp"
	"altalune.id/oagent/gen/go/webhook/v1/webhookv1connect"
	"altalune.id/oagent/httpserver"
	"altalune.id/oagent/internal/auth"
	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/controlplane"
	"altalune.id/oagent/internal/install"
	"altalune.id/oagent/internal/integration"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tokens"
	"altalune.id/oagent/internal/legal"
	mcpinternal "altalune.id/oagent/internal/mcp"
	"altalune.id/oagent/internal/org/invite"
	"altalune.id/oagent/internal/permission"
	"altalune.id/oagent/internal/web"
	"altalune.id/oagent/internal/web/layout"
	"altalune.id/oagent/internal/web/middleware"
	"altalune.id/oagent/internal/web/widgetui"
	"altalune.id/oagent/internal/widget"
	rootmcp "altalune.id/oagent/mcp"
	"altalune.id/oagent/scope"
)

const requestDeadline = 10 * time.Second

// NOTE: these wait on a third party (webhook receiver, remote MCP server, embedding model, object storage), so no deadline.
func deadlineExemptRPCs() []string {
	return []string{
		webhookv1connect.WebhookServicePingWebhookProcedure,
		mcpserverv1connect.McpServerServiceListMcpServerToolsProcedure,
		knowledgev1connect.KnowledgeServiceTestSearchProcedure,
		knowledgev1connect.KnowledgeServiceCompleteUploadProcedure,
	}
}

// SECURITY: the lockdown switch; /api, /mcp and the console refuse a request without a credential. Revert its commit to undo.
const requireCredentials = true

func httpConfig(c config.HTTPConfig) httpserver.Config {
	return httpserver.Config{Name: "http", Addr: c.Addr, ShutdownGrace: c.ShutdownGrace}
}

func buildAPIHandler(
	svcs *Services,
	unexpected apperror.UnexpectedFunc,
	cfg config.APIConfig,
	basePath string,
	log *slog.Logger,
) http.Handler {
	if svcs == nil || svcs.Orgs == nil {
		return nil
	}
	opts := controlplane.Options{
		OpenAPIEnabled: cfg.OpenAPI.Enabled,
		Authn: authn.InterceptorOptions{
			Chain:        apiChain(svcs),
			KeyPrefix:    svcs.KeyScheme.Prefix(),
			CookieSecret: svcs.StateSecret,
			Permissions:  permission.Table(),
			Required:     requireCredentials,
			Throttle:     apiThrottle(svcs),
			Logger:       log,
		},
		Validator:       svcs.Validator,
		RequestDeadline: requestDeadline,
		DeadlineExempt:  deadlineExemptRPCs(),
	}
	if cfg.OpenAPI.RequireBasicAuth {
		opts.OpenAPIBasicAuth = &controlplane.BasicAuth{User: cfg.OpenAPI.BasicAuthUser, Password: cfg.OpenAPI.BasicAuthPassword}
	}
	var integrations *integration.IntegrationService
	if svcs.Integrations != nil {
		integrations = integration.NewControlPlane(svcs.Integrations, newPublicIDs(svcs), integrationPeople{users: svcs.Users})
	}
	var channels *channel.ChannelService
	if svcs.Channels != nil {
		channels = channel.NewControlPlane(svcs.Channels, newPublicIDs(svcs), integrationPeople{users: svcs.Users}, svcs.ChannelOptions)
	}
	h := controlplane.New(controlplane.Services{
		Orgs:           svcs.Orgs,
		Projects:       svcs.Projects,
		Agents:         svcs.Agents,
		APIKeys:        svcs.APIKeys,
		Webhooks:       svcs.Webhooks,
		ModelProviders: svcs.ModelProviders,
		WebTools:       svcs.WebTools,
		MCPServers:     svcs.MCPServers,
		Integrations:   integrations,
		Knowledge:      svcs.Knowledge,
		Channels:       channels,
		Runs:           svcs.Runs,
		EndUsers:       runPeople{users: svcs.EndUsers},
		People:         svcs.EndUsers,
		Memory:         svcs.Memory,
		Widgets:        svcs.Widgets,
		WidgetAgents:   widgetAgents{agents: svcs.Agents},
		PeopleActivity: endUserActivity{store: svcs.RunStore},
		Approvals:      svcs.Approvals,
		ApprovalRefs:   approvalRefs{publicIDs: newPublicIDs(svcs), svcs: svcs},
		ApprovalNames:  approvalNames{svcs: svcs},
		Users:          svcs.Users,
		Members:        svcs.Members,
		Roles:          svcs.Roles,
		Invites:        svcs.Invites,
		Admin:          svcs.Admin,
		Auth:           svcs.Auth,
		Refs:           newPublicIDs(svcs),

		Passwords: svcs.Caps.Passwords,
	}, unexpected, opts).Handler(basePath)
	if requireCredentials && svcs.Caps.BasicAuth {
		h = auth.BasicChallenge(h)
	}
	return h
}

// NOTE: nil before the lockdown; local mode sends a signed-out caller to /login, basic mode challenges.
func buildConsoleGate(cfg config.Config, svcs *Services) func(http.Handler) http.Handler {
	if !requireCredentials || svcs == nil {
		return nil
	}
	if svcs.Caps.BasicAuth {
		return auth.ConsoleGate(cfg.HTTP.BasePath, svcs.Auth)
	}
	return auth.ConsoleGate(cfg.HTTP.BasePath, nil)
}

func apiAudience(cfg config.Config) string {
	if cfg.API.Audience != "" {
		return cfg.API.Audience
	}
	return publicBase(cfg.HTTP) + "/api"
}

// SECURITY: RFC 8707: pinned to the API audience, so a token minted for another resource is refused; nil without oidc.issuer.
func buildAPITokens(cfg config.Config, client *http.Client) (tokens.Verifier, error) {
	if !cfg.OIDC.Enabled() {
		return nil, nil
	}
	tc := tokens.Config{Issuer: cfg.OIDC.Issuer, Audience: apiAudience(cfg), ClockSkew: cfg.MCP.ClockSkew}
	return tokens.NewVerifier(tc, oidcrp.NewKeySource(cfg.OIDC.Issuer, client))
}

// NOTE: nil without oidc.issuer; the RFC 9728 document is mounted at the root, outside http.basePath, as RFC 9728 Section 3.1 places it.
func buildAPIResource(cfg config.Config, log *slog.Logger) (map[string]http.Handler, error) {
	if !cfg.OIDC.Enabled() {
		return nil, nil
	}
	r, err := tokens.NewResource(apiAudience(cfg))
	if err != nil {
		return nil, fmt.Errorf("boot: api resource: %w", err)
	}
	log.Info("boot: api oauth on",
		"audience", r.Identifier, "metadata", r.MetadataPath, "issuer", cfg.OIDC.Issuer, "cli_client", cfg.OIDC.CLIClientID != "")
	return map[string]http.Handler{r.MetadataPath: r.CLIMetadataHandler(cfg.OIDC.Issuer, apiScopes(), cfg.OIDC.CLIClientID)}, nil
}

// SECURITY: only scopes a token may hold are offered; markers such as authz.NoToken drop out through scope.Valid.
func apiScopes() []string {
	out := map[string]struct{}{}
	for _, perms := range permission.Table() {
		for _, s := range perms {
			if scope.Valid(s) && scope.Holds(s, scope.HolderPerson) {
				out[s] = struct{}{}
			}
		}
	}
	return slices.Sorted(maps.Keys(out))
}

func apiChain(svcs *Services) authn.Chain {
	chain := authn.Chain{svcs.KeyAuthn}
	if svcs.Caps.LocalLogin {
		chain = append(chain, auth.SessionAuthenticator{Sessions: svcs.Sessions, Auth: svcs.Auth})
	}
	if svcs.APITokens != nil {
		chain = append(chain, auth.TokenAuthenticator{Verifier: svcs.APITokens, Auth: svcs.Auth})
	}
	if svcs.Caps.BasicAuth {
		chain = append(chain, auth.BasicAuthenticator{Auth: svcs.Auth})
	}
	return chain
}

func buildMCPHandler(srv *rootmcp.Server, svcs *Services, resource tokens.Resource, log *slog.Logger) http.Handler {
	h := mcpHTTPHandler(srv)
	if h == nil {
		return nil
	}
	h = mcpinternal.Authenticate(mcpinternal.AuthOptions{
		Chain:      mcpChain(svcs),
		KeyPrefix:  svcs.KeyScheme.Prefix(),
		Required:   requireCredentials,
		Resource:   resource,
		ToolScopes: toolScopes(srv.Registry()),
		Throttle:   apiThrottle(svcs),
		Logger:     log,
	})(h)
	return mcpinternal.Deadline(requestDeadline, knowledgev1mcp.KnowledgeTestSearchToolName, mcpserverv1mcp.McpServerToolsToolName)(h)
}

// SECURITY: no session authenticator — /mcp has no CSRF guard, so a browser cookie must never act on it.
func mcpChain(svcs *Services) authn.Chain {
	chain := authn.Chain{svcs.KeyAuthn}
	if svcs.MCPTokens != nil {
		chain = append(chain, auth.TokenAuthenticator{Verifier: svcs.MCPTokens, Auth: svcs.Auth})
	}
	if svcs.Caps.BasicAuth {
		chain = append(chain, auth.BasicAuthenticator{Auth: svcs.Auth})
	}
	return chain
}

// SECURITY: behind a proxy the Host header is not the public origin, so the configured baseURL origin is trusted explicitly.
func buildCrossOrigin(baseURL string) (*http.CrossOriginProtection, error) {
	cop := http.NewCrossOriginProtection()
	if baseURL == "" {
		return cop, nil
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("boot: http.baseURL: %w", err)
	}
	if err := cop.AddTrustedOrigin(u.Scheme + "://" + u.Host); err != nil {
		return nil, fmt.Errorf("boot: http.baseURL origin: %w", err)
	}
	return cop, nil
}

func warnSampleLegal(cfg config.Config, log *slog.Logger, serving bool) {
	if log == nil || !serving || cfg.Env == config.EnvDevelopment || cfg.Mode == config.ModeCloud {
		return
	}
	var missing []string
	if cfg.Compliance.TermsURL == "" {
		missing = append(missing, "compliance.termsURL")
	}
	if cfg.Compliance.PrivacyURL == "" {
		missing = append(missing, "compliance.privacyURL")
	}
	if len(missing) == 0 {
		return
	}
	log.Warn("boot: serving the built-in terms/privacy, which name altalune.id; set compliance.termsURL and compliance.privacyURL",
		slog.String("missing", strings.Join(missing, " ")))
}

func buildRoutes(cfg config.Config, svcs *Services, log *slog.Logger, unexpected apperror.UnexpectedFunc) []web.Registrar {
	kit := layout.Kit{BasePath: cfg.HTTP.BasePath, Log: log, Unexpected: unexpected, Version: web.StaticVersion}
	legalOpts := legal.WebOpts{
		Kit: kit, TermsURL: cfg.Compliance.TermsURL, PrivacyURL: cfg.Compliance.PrivacyURL, Contact: cfg.Compliance.ContactEmail,
	}
	if svcs == nil || !svcs.Caps.LocalLogin {
		return []web.Registrar{legal.NewWeb(legalOpts)}
	}
	sessions := cookieSessions(cfg, svcs)
	limits := authLimits(cfg, svcs)
	legalOpts.Service = svcs.Legal
	legalOpts.Sessions = sessions
	legalOpts.RequireAcceptance = cfg.Compliance.RequireAcceptance
	routes := []web.Registrar{
		legal.NewWeb(legalOpts),
		consoleWeb(cfg, svcs, kit, sessions, limits),
		install.NewWeb(install.WebOpts{
			Kit:       kit,
			Installer: svcs.Install,
			SignIn:    svcs.Auth,
			Sessions:  sessions,
			Token:     svcs.InstallToken,
			Required:  svcs.InstallRequired,
			Secret:    svcs.StateSecret,
			Secure:    cfg.HTTP.CookieSecure,
			Consent:   consentData(cfg),
			OIDCLabel: cfg.OIDC.ButtonLabel,
		}),
		invite.NewWeb(invite.WebOpts{
			Kit:          kit,
			Invites:      svcs.Invites,
			Users:        svcs.Users,
			Members:      svcs.Members,
			Orgs:         memberOrgs{orgs: svcs.Orgs},
			OrgLinks:     memberOrgs{orgs: svcs.Orgs},
			People:       memberPeople{users: svcs.Users},
			SignIn:       svcs.Auth,
			Sessions:     sessions,
			Consent:      consentData(cfg),
			Methods:      inviteMethods(svcs),
			OIDCLabel:    cfg.OIDC.ButtonLabel,
			StateSecret:  svcs.StateSecret,
			CookieSecure: cfg.HTTP.CookieSecure,
			Limits:       limits,
		}),
	}
	if svcs.OAuthGrants != nil {
		connect := integration.NewWeb(integration.WebOpts{Kit: kit, Service: svcs.Integrations, Refs: newPublicIDs(svcs)})
		channels := channel.NewWeb(channel.WebOpts{Kit: kit, Service: svcs.Channels, Connector: svcs.OAuthGrants})
		routes = append(routes, svcs.OAuthGrants.Web(kit), connect, channels)
	}
	return routes
}

// NOTE: nil without the widget service, so no iframe page is mounted.
func buildEmbed(cfg config.Config, svcs *Services, lims limiters, unexpected apperror.UnexpectedFunc) http.Handler {
	if svcs == nil || svcs.Widgets == nil {
		return nil
	}
	base := strings.TrimRight(cfg.HTTP.BasePath, "/")
	return widget.NewWeb(widget.WebOpts{
		Service: svcs.Widgets,
		Limiter: lims.shared, TrustedProxyHops: cfg.HTTP.TrustedProxyHops, ClientIPHeader: cfg.HTTP.ClientIPHeader,
		EmbedHost: cfg.Widget.EmbedHost, Cloud: cfg.Mode == config.ModeCloud,
		BasePath: base, Script: base + "/widget/v1/inline.js?v=" + widgetui.BundleVersion(),
		Unexpected: unexpected,
	})
}

func withEmbed(s httpSurfaces, cfg config.Config, svcs *Services, lims limiters, unexpected apperror.UnexpectedFunc) httpSurfaces {
	s.embedHost, s.embed = cfg.Widget.EmbedHost, buildEmbed(cfg, svcs, lims, unexpected)
	return s
}

func authLimits(cfg config.Config, svcs *Services) auth.Limits {
	return auth.Limits{Limiter: svcs.AuthLimiter, TrustedProxyHops: cfg.HTTP.TrustedProxyHops, ClientIPHeader: cfg.HTTP.ClientIPHeader}
}

func consentData(cfg config.Config) layout.ConsentData {
	return layout.ConsentData{
		TermsURL:   cfg.Compliance.TermsURL,
		PrivacyURL: cfg.Compliance.PrivacyURL,
		Required:   cfg.Compliance.RequireAcceptance,
	}
}

func cookieSessions(cfg config.Config, svcs *Services) auth.CookieSessions {
	return auth.CookieSessions{
		Store:  svcs.Sessions,
		Secret: svcs.StateSecret,
		Cookie: session.CookieOptions{Path: layout.Path(cfg.HTTP.BasePath, ""), Secure: cfg.HTTP.CookieSecure},
		TTL:    cfg.Auth.SessionTTL,
	}
}

func buildSessionMiddleware(basePath string, svcs *Services, unexpected apperror.UnexpectedFunc) func(http.Handler) http.Handler {
	if svcs == nil || !svcs.Caps.LocalLogin {
		return nil
	}
	return middleware.Session(middleware.SessionConfig{
		Store:      svcs.Sessions,
		Secret:     svcs.StateSecret,
		Auth:       svcs.Auth,
		Unexpected: unexpected,
		OwnPaths:   []string{layout.Path(basePath, "/welcome"), layout.Path(basePath, "/logout"), layout.Path(basePath, "/invite/switch")},
	})
}

type httpSurfaces struct {
	log          *slog.Logger
	unexpected   apperror.UnexpectedFunc
	probes       web.Registrar
	basePath     string
	api          http.Handler
	dataPlane    http.Handler
	ingest       http.Handler
	console      http.Handler
	embedHost    string
	embed        http.Handler
	consoleTry   map[string]http.Handler
	mcp          http.Handler
	resourceDocs map[string]http.Handler
	routes       []web.Registrar

	installRequired *atomic.Bool
	session         func(http.Handler) http.Handler
	consoleGate     func(http.Handler) http.Handler

	requireAcceptance bool
	termsUpdated      time.Time
	crossOrigin       *http.CrossOriginProtection
}

func buildHTTPHandler(s httpSurfaces) http.Handler {
	return web.NewServer(web.ServerOpts{
		APIHandler: s.api,
		DataPlane:  s.dataPlane,
		Ingest:     s.ingest,
		MCPHandler: s.mcp,
		Console:    s.console,
		Widget:     widgetui.Handler(),
		Embed:      s.embed,
		EmbedHost:  s.embedHost,
		Routes:     s.routes,

		ConsoleRoutes: s.consoleTry,
		NotFound:      notFoundPage(layout.Kit{BasePath: s.basePath, Log: s.log, Unexpected: s.unexpected, Version: web.StaticVersion}),
		BasePath:      s.basePath,
		Log:           s.log,
		Unexpected:    s.unexpected,
		Probes:        s.probes,

		ResourceMetadata: s.resourceDocs,

		Gate:        install.InstallGate(s.basePath, s.installRequired),
		Session:     s.session,
		SessionGate: legal.WelcomeGate(s.basePath, s.requireAcceptance, s.termsUpdated),
		ConsoleGate: s.consoleGate,
		CrossOrigin: s.crossOrigin,
	})
}

func notFoundPage(kit layout.Kit) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kit.Render(w, r, http.StatusNotFound, layout.Error(kit.Layout("Page not found"), "There is no page at this address."))
	})
}

func consoleWeb(cfg config.Config, svcs *Services, kit layout.Kit, sessions auth.CookieSessions, limits auth.Limits) *auth.Web {
	w := auth.NewWeb(kit, svcs.Auth, sessions, newPublicIDs(svcs)).WithLimits(limits)
	if svcs.OIDC != nil {
		w.WithOIDC(auth.OIDCSignIn{
			Provider: svcs.OIDC, ButtonLabel: cfg.OIDC.ButtonLabel, IssuerHost: cfg.OIDC.IssuerHost(),
			SignedOut: publicBase(cfg.HTTP) + "/login", OpenSignup: cfg.OpenSignup(), RememberLastUser: cfg.Auth.RememberLastUser,
		})
	}
	if !svcs.Caps.Passwords {
		return w.WithoutPasswords()
	}
	return w.WithResets(svcs.Resets)
}

func inviteMethods(svcs *Services) []string {
	var methods []string
	if svcs.Caps.Passwords {
		methods = append(methods, invite.MethodPassword)
	}
	if svcs.OIDC != nil {
		methods = append(methods, invite.MethodOIDC)
	}
	return methods
}
