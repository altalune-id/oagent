package boot

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/apikey"
	"altalune.id/oagent/internal/approval"
	"altalune.id/oagent/internal/auth"
	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/channel/openwa"
	"altalune.id/oagent/internal/controlplane"
	"altalune.id/oagent/internal/enduser"
	"altalune.id/oagent/internal/ingest"
	"altalune.id/oagent/internal/install"
	"altalune.id/oagent/internal/integration"
	"altalune.id/oagent/internal/kernel"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/capabilities"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/mailqueue"
	"altalune.id/oagent/internal/kernel/outbox"
	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/storage"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/kernel/tokens"
	"altalune.id/oagent/internal/kernel/usage"
	"altalune.id/oagent/internal/knowledge"
	"altalune.id/oagent/internal/legal"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/memory"
	"altalune.id/oagent/internal/modelprovider"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/org/invite"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/org/role"
	"altalune.id/oagent/internal/project"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/user"
	"altalune.id/oagent/internal/webhook"
	"altalune.id/oagent/internal/webtool"
	"altalune.id/oagent/internal/widget"
	"altalune.id/oagent/mailer"
	"altalune.id/oagent/sealer"
)

const keyUsageInterval = 30 * time.Second

// Services is every store and service the composition root wires.
type Services struct {
	Limits             *limits.Service
	Audit              *audit.Writer
	Admin              *admin.Service
	OrgStore           org.Store
	Orgs               *org.Service
	ProjectStore       project.Store
	Projects           *project.Service
	AgentStore         agent.Store
	Agents             *agent.Service
	APIKeyStore        apikey.Store
	APIKeys            *apikey.Service
	KeyScheme          apikey.Scheme
	KeyAuthn           *apikey.Authenticator
	KeyUsage           *usage.Worker
	Outbox             outbox.Store
	WebhookStore       webhook.Store
	Webhooks           *webhook.Service
	ModelProviders     *modelprovider.Service
	ModelProviderStore modelprovider.Store
	WebTools           *webtool.Service
	MCPServers         *mcpserver.Service
	// OAuthGrants is nil without oidc.issuer.
	OAuthGrants        *oauthgrant.Service
	Integrations       *integration.Service
	Knowledge          *knowledge.Service
	KnowledgeRetriever knowledge.Retriever
	MemoryDrivers      map[memory.Backend]memory.Facts
	MemoryStores       memory.Store
	Memory             *memory.Service
	Widgets            *widget.Service
	Files              *storage.Service
	MCPServerStore     mcpserver.Store
	Channels           *channel.Service
	ChannelStore       channel.Store
	// ChannelOptions are the server settings the channel API reports.
	ChannelOptions channel.ControlPlaneOptions
	// ChannelProvider talks to GOpenWA; ChannelReplier sends settled channel runs' replies through it.
	ChannelProvider channel.Provider
	ChannelReplier  *channel.Replier
	EndUsers        *enduser.Service
	Approvals       *approval.Service
	RunStore        run.Store
	// RunPruner deletes idle openai and anonymous widget threads.
	RunPruner run.Pruner
	// RunRate is the project run rate, shared by the run core and the data plane.
	RunRate run.RateCap
	Runs    *run.Service
	// RunTurns is the run-turns worker; RunKicker reaches it, through the queue when it is on.
	RunTurns  *run.Runner
	RunKicker run.Kicker
	// RuntimeReady is true when runtime.url names an agent runtime; without one the data plane answers 503 before writing.
	RuntimeReady bool
	// ConsoleURL is the console's absolute root without a trailing slash, the base of every server-side link into it.
	ConsoleURL string
	Sealer     sealer.Sealer
	Mailer     mailer.Mailer
	MailQueue  mailqueue.Store
	Users      *user.Service
	Members    *member.Service
	Roles      *role.Service
	Invites    *invite.Service
	Sessions   session.Store
	Auth       *auth.Service
	Resets     *auth.Resets
	// OIDC is the relying party at oidc.issuer, or nil without one.
	OIDC auth.OIDCProvider
	// MCPTokens verifies the provider's access tokens on /mcp, or is nil without MCP OAuth.
	MCPTokens tokens.Verifier
	// APITokens verifies the provider's access tokens on /api, or is nil without oidc.issuer.
	APITokens       tokens.Verifier
	Install         *install.Service
	Legal           *legal.Service
	InstallToken    install.Token
	InstallRequired *atomic.Bool
	Caps            capabilities.Capabilities
	AuthLimiter     ratelimit.Limiter
	APILimiter      ratelimit.Refunder
	StateSecret     []byte
	Validator       *controlplane.Validator
}

func buildServices(k kernel.Kernel, cfg config.Config) *Services {
	orgStore := org.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	projectStore := project.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	agentStore := agent.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	apiKeyStore := apikey.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)

	uow := db.NewTransactor(k.Pool)
	caps := capabilities.From(capabilitiesConfig(cfg))
	lim := limits.NewService(limits.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix), limitsConfig(cfg))
	auditor := audit.NewWriter(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	projects := project.NewService(projectStore, uow, k.Reporter.Unexpected).WithLimits(lim)
	users := user.NewService(user.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix), k.Reporter.Unexpected)
	members := member.NewService(member.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix), uow, k.Reporter.Unexpected).
		WithLimits(lim).
		WithStaff(caps.Staff).
		WithAuditor(auditor)
	roles := role.NewService(role.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix), uow, k.Reporter.Unexpected).
		WithActors(members).
		WithLimits(lim).
		WithAuditor(auditor)
	members.WithRoles(customRoles{roles: roles})
	orgs := org.NewService(orgStore, uow, k.Reporter.Unexpected).
		WithCreation(caps.OrgCreation).
		WithAuditor(auditor).
		WithLimits(lim).
		WithStaffLookup(members).
		WithMemberRoles(orgMemberRoles{members: members}).
		WithAfterCreate(func(ctx context.Context, o *org.Org) error {
			if err := ownNewOrg(ctx, members, o); err != nil {
				return err
			}
			_, err := projects.Create(ctx, project.CreateRequest{OrgID: o.ID, Slug: project.DefaultSlug, Name: project.DefaultName})
			return err
		})
	members.WithSystemOrg(systemOrgID{orgs: orgs})
	roles.WithSystemOrg(systemOrgID{orgs: orgs}, cfg.Mode == config.ModeCloud)

	sl := buildSealer(cfg.Secrets)
	outboxStore := outbox.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	webhookStore := webhook.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	projectOwners := projectOrgs{projects: projects}
	webhooks := webhook.NewService(
		webhookStore, k.Log, k.Reporter.Unexpected, sl, outboxStore,
		refResolver{projects: projects, orgs: orgs}, append(webhookServiceOpts(cfg), webhook.WithProjects(projectOwners))...,
	)

	providerStore := modelprovider.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	providers := configureModelProviders(modelprovider.NewService(providerStore, uow, k.Reporter.Unexpected).
		WithSealer(sl).WithUsage(providerUsage{agents: agentStore}).WithProjects(projectOwners), cfg)
	webToolStore := webtool.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	webTools := webtool.NewService(webToolStore, k.Reporter.Unexpected).WithSealer(sl).WithUsers(webSearchUsers{agents: agentStore})
	serverStore := mcpserver.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	servers := configureMCPServers(mcpserver.NewService(serverStore, uow, k.Reporter.Unexpected).
		WithSealer(sl).WithUsage(serverUsage{agents: agentStore}).WithProjects(projectOwners), cfg, k.Log)

	agents := agent.NewService(agentStore, uow, k.Reporter.Unexpected).WithLimits(lim).WithPublisher(webhooks).WithProjects(projectOwners).
		WithProviders(grantProviders{providers: providers}).WithMCPServers(grantServers{servers: servers}).
		WithLocker(grantLocker{providers: providerStore, servers: serverStore}).WithWebSearch(grantWebSearch{web: webTools})

	keyScheme := apikey.NewScheme("")
	owners := ownerRoles{members: members, users: users}
	apiKeys := apikey.NewService(apiKeyStore, keyScheme, projectIDs{projects: projects}, k.Reporter.Unexpected).
		WithOwnerRoles(owners).
		WithPersonalKeys(caps.PersonalKeys).
		WithAuditor(auditor, uow)
	keyUsage := usage.New("apikey-usage", apiKeyStore, keyUsageInterval, k.Log)
	keyAuthn := apikey.NewAuthenticator(apiKeyStore, keyUsage, keyScheme, owners, k.Reporter.Unexpected).
		WithContact(cfg.Compliance.ContactEmail)
	sessions := buildSessionStore(k, cfg, sl, secretsLog(k.Log, caps))
	mailQueue := buildMailQueue(k.Pool, cfg, sl)
	terms := buildLegal(k, cfg, users)
	invites := invite.NewService(invite.Deps{
		Store:      invite.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix),
		Transactor: uow,
		Members:    members,
		Mail:       mailQueue,
		Users:      users,
		Terms:      terms,
		Events:     webhooks,
		Orgs:       memberOrgs{orgs: orgs},
		People:     memberPeople{users: users},
		From:       cfg.Mail.From,
		BaseURL:    publicBase(cfg.HTTP),
		Unexpected: k.Reporter.Unexpected,
	}).WithLimits(lim).WithAuditor(auditor)
	authn := auth.NewService(auth.Deps{
		Users:      users,
		Members:    members,
		Orgs:       orgs,
		Projects:   projects,
		Sessions:   sessions,
		Passwords:  users,
		Basic:      basicCredentials(cfg, caps),
		Profiles:   users,
		Transactor: uow,
		Mail:       mailQueue,
		From:       cfg.Mail.From,
		BaseURL:    publicBase(cfg.HTTP),
		Identities: users,
		Invites:    oidcInvites{invites: invites},
		MyInvites:  myInvites{invites: invites},
		OrgCreator: orgs,
		Issuer:     cfg.OIDC.NormalizedIssuer(),
		OpenSignup: cfg.OpenSignup(),
		SignIns:    users,
		Contact:    cfg.Compliance.ContactEmail,
	}).WithStaff(caps.Staff)
	installer := install.NewService(uow, users, orgs, members, projects)
	if !cfg.PasswordsOn() {
		installer.WithoutPasswords(invites)
	}

	svcs := &Services{
		ConsoleURL:         publicBase(cfg.HTTP) + "/console",
		Limits:             lim,
		Audit:              auditor,
		OrgStore:           orgStore,
		Orgs:               orgs,
		ProjectStore:       projectStore,
		Projects:           projects,
		AgentStore:         agentStore,
		Agents:             agents,
		APIKeyStore:        apiKeyStore,
		APIKeys:            apiKeys,
		KeyScheme:          keyScheme,
		KeyAuthn:           keyAuthn,
		KeyUsage:           keyUsage,
		Outbox:             outboxStore,
		WebhookStore:       webhookStore,
		Webhooks:           webhooks,
		ModelProviders:     providers,
		ModelProviderStore: providerStore,
		WebTools:           webTools,
		MCPServers:         servers,
		EndUsers: enduser.NewService(enduser.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix), uow, k.Reporter.Unexpected).
			WithLogger(orDiscard(k.Log)).WithKeyHints(keyHints{keys: apiKeyStore}).WithMembers(memberNames{users: users}),
		MCPServerStore: serverStore,
		MemoryDrivers:  memoryDrivers(cfg, k),
		MemoryStores:   memory.NewPostgresStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix),
		Sealer:         sl,
		MailQueue:      mailQueue,
		Users:          users,
		Members:        members,
		Roles:          roles,
		Sessions:       sessions,
		Auth:           authn,
		Install:        installer,
		Legal:          terms,
		Invites:        invites,
		Caps:           caps,
		AuthLimiter:    ratelimit.Disabled(),
		OIDC:           buildOIDCProvider(cfg),
	}
	svcs.Resets = auth.NewResets(auth.ResetDeps{
		Store:      auth.NewResetStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix),
		Transactor: uow,
		Users:      users,
		Passwords:  users,
		Sessions:   sessions,
		Mail:       svcs.MailQueue,
		From:       cfg.Mail.From,
		BaseURL:    publicBase(cfg.HTTP),
	})
	provider := openwa.New(channelPrivateHosts(cfg))
	svcs.ChannelProvider = provider
	svcs.ChannelStore = channel.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)
	svcs.Channels = channel.NewService(svcs.ChannelStore, uow, newPublicIDs(svcs), k.Reporter.Unexpected).
		WithSealer(sl).WithPublisher(webhooks).WithAllowPrivateHosts(channelPrivateHosts(cfg)).WithLogger(orDiscard(k.Log)).
		WithRegistrar(provider)
	svcs.ChannelOptions = channel.ControlPlaneOptions{
		HooksURL:       channelHooksURL(cfg.HTTP),
		DefaultBaseURL: cfg.Channel.DefaultOpenwaBaseURL,
		MaxMessageAge:  cfg.Channel.MaxMessageAge,
	}
	svcs.Approvals = approval.NewService(approval.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix), uow,
		approvalRefs{publicIDs: newPublicIDs(svcs), svcs: svcs}, k.Reporter.Unexpected).
		WithPublisher(webhooks).WithKicker(approvalKicker{svcs: svcs})
	svcs.OAuthGrants = buildOAuthGrants(k, cfg, svcs)
	svcs.Integrations = buildIntegrations(cfg, svcs, uow, k.Reporter.Unexpected)
	wireGrants(svcs.OAuthGrants, servers, roles, svcs.Integrations, svcs.Channels, svcs.ChannelStore, provider)
	members.WithEffects(memberEffects(cfg, svcs)).WithDirectory(memberDirectory{users: users, orgs: orgs})
	installer.WithTerms(svcs.Legal)
	svcs.Widgets = widget.NewService(widget.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix), uow, k.Reporter.Unexpected).
		WithAgents(widgetAgents{agents: agents}).WithAuditor(auditor).WithSigningSecret(widgetSecret(cfg)).
		WithServer(widgetServer(cfg)).WithMeter(k.Meter).WithLogger(k.Log)
	svcs.Memory = memoryService(svcs, cfg, uow, k.Reporter.Unexpected)
	svcs.Agents.WithMemory(grantMemory{memory: svcs.Memory})
	authn.WithSupport(auditor, newPublicIDs(svcs))
	svcs.Admin = admin.NewService(lim, adminRefs{publicIDs: newPublicIDs(svcs)}).WithAuditor(auditor, uow, systemOrgID{orgs: orgs}).
		WithSupport(admin.SupportDeps{Sessions: sessions, Ender: authn, Members: members, Orgs: orgs, Mail: mailQueue, From: cfg.Mail.From}).
		WithPlatform(admin.PlatformDeps{
			Directory: admin.NewDirectory(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix),
			Projects:  projects, Users: users, Staff: members, Sessions: sessions, Activity: auditor, Members: members,
		})
	return svcs
}

func channelHooksURL(c config.HTTPConfig) string {
	if c.BaseURL == "" {
		return ""
	}
	return publicBase(c) + ingest.DefaultBasePath + "/" + channel.ProviderOpenWA
}

// SECURITY: GOpenWA on a private network is allowed outside production, or when the operator sets channel.allowPrivateHosts.
func channelPrivateHosts(cfg config.Config) bool {
	return cfg.Channel.AllowPrivateHosts || !cfg.Env.IsProduction()
}

func buildLegal(k kernel.Kernel, cfg config.Config, users *user.Service) *legal.Service {
	l := legal.NewService(users).WithStore(legal.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix), db.NewTransactor(k.Pool))
	if cfg.Compliance.TermsURL != "" || cfg.Compliance.PrivacyURL != "" {
		l.WithExternalTerms(cfg.Compliance.TermsUpdated())
	}
	return l
}

func memberEffects(cfg config.Config, s *Services) member.Effects {
	e := member.Effects{
		Sessions: s.Sessions,
		Keys:     s.APIKeys,
		People:   memberPeople{users: s.Users},
		Orgs:     memberOrgs{orgs: s.Orgs},
		Mail:     s.MailQueue,
		From:     cfg.Mail.From,
		BaseURL:  publicBase(cfg.HTTP),
	}
	if s.OAuthGrants != nil {
		e.Grants = s.OAuthGrants
	}
	return e
}

type memberPeople struct{ users *user.Service }

func (p memberPeople) Contact(ctx context.Context, userID uuid.UUID) (email, name string, err error) {
	u, err := p.users.ByID(ctx, userID)
	if err != nil {
		return "", "", err
	}
	return u.Email, u.Name, nil
}

func (p memberPeople) PublicID(ctx context.Context, userID uuid.UUID) (string, error) {
	u, err := p.users.ByID(ctx, userID)
	if err != nil {
		return "", err
	}
	return u.PublicID, nil
}

type memberDirectory struct {
	users *user.Service
	orgs  *org.Service
}

func (d memberDirectory) UserIDByEmail(ctx context.Context, email string) (uuid.UUID, error) {
	u, err := d.users.FindByEmail(ctx, email)
	if err != nil {
		return uuid.Nil, err
	}
	return u.ID, nil
}

func (d memberDirectory) UserPublicID(ctx context.Context, id uuid.UUID) (string, error) {
	u, err := d.users.ByID(ctx, id)
	if err != nil {
		return "", err
	}
	return u.PublicID, nil
}

func (d memberDirectory) UserRef(ctx context.Context, id uuid.UUID) (publicID, email string, err error) {
	u, err := d.users.ByID(ctx, id)
	if err != nil {
		return "", "", err
	}
	return u.PublicID, u.Email, nil
}

func (d memberDirectory) OrgIDByPublicID(ctx context.Context, publicID string) (uuid.UUID, error) {
	o, err := d.orgs.ByPublicID(ctx, publicID)
	if err != nil {
		return uuid.Nil, err
	}
	return o.ID, nil
}

type memberOrgs struct{ orgs *org.Service }

func (o memberOrgs) Name(ctx context.Context, orgID uuid.UUID) (string, error) {
	got, err := o.orgs.Get(ctx, orgID)
	if err != nil {
		return "", err
	}
	return got.Name, nil
}

func (o memberOrgs) Slug(ctx context.Context, orgID uuid.UUID) (string, error) {
	got, err := o.orgs.Get(ctx, orgID)
	if err != nil {
		return "", err
	}
	return got.Slug, nil
}

// webhookServiceOpts allows http:// endpoint URLs outside production (dev/self-hosted).
func webhookServiceOpts(cfg config.Config) []webhook.ServiceOption {
	if cfg.Env.IsProduction() {
		return nil
	}
	return []webhook.ServiceOption{webhook.WithAllowInsecureURL()}
}

type refResolver struct {
	projects *project.Service
	orgs     *org.Service
}

func (r refResolver) ProjectRef(ctx context.Context, projectID uuid.UUID) (slug, publicID string, err error) {
	pr, err := r.projects.Get(ctx, projectID)
	if err != nil {
		return "", "", err
	}
	return pr.Slug, pr.PublicID, nil
}

func (r refResolver) OrgRef(ctx context.Context, orgID uuid.UUID) (publicID string, err error) {
	o, err := r.orgs.Get(ctx, orgID)
	if err != nil {
		return "", err
	}
	return o.PublicID, nil
}

type projectIDs struct{ projects *project.Service }

func (p projectIDs) ProjectIDs(ctx context.Context, orgID uuid.UUID) ([]uuid.UUID, error) {
	list, err := p.projects.List(ctx, orgID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, pr := range list {
		ids = append(ids, pr.ID)
	}
	return ids, nil
}

type ownerRoles struct {
	members *member.Service
	users   *user.Service
}

func (o ownerRoles) Suspended(ctx context.Context, userID uuid.UUID) (bool, error) {
	u, err := o.users.ByID(ctx, userID)
	if err != nil {
		return false, err
	}
	return u.Suspended(), nil
}

func (o ownerRoles) Permissions(ctx context.Context, orgID, userID uuid.UUID) (perms []string, ok bool, err error) {
	m, err := o.members.Find(ctx, orgID, userID)
	if member.IsNotFoundError(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	perms, err = o.members.PermissionsOf(ctx, m)
	if err != nil {
		return nil, false, err
	}
	return perms, true, nil
}

type projectOrgs struct{ projects *project.Service }

func (p projectOrgs) OrgOf(ctx context.Context, projectID uuid.UUID) (uuid.UUID, error) {
	pr, err := p.projects.Get(ctx, projectID)
	if err != nil {
		return uuid.Nil, err
	}
	return pr.OrgID, nil
}

func capabilitiesConfig(cfg config.Config) capabilities.Config {
	return capabilities.Config{
		Selfhosted: cfg.Mode == config.ModeSelfhosted,
		Cloud:      cfg.Mode == config.ModeCloud,
		BasicAuth:  cfg.Auth.Mode == config.AuthModeBasic,
		EnvGenesis: cfg.Auth.Genesis.Email != "",
		Passwords:  cfg.PasswordsOn(),
	}
}

type oidcInvites struct{ invites *invite.Service }

func (c oidcInvites) Seat(ctx context.Context, publicID string) (*auth.Seat, error) {
	inv, err := c.invites.Landing(ctx, publicID)
	if err != nil {
		return nil, noSeat(err)
	}
	if usable := c.invites.Usable(inv) == nil; !usable {
		return nil, nil
	}
	return &auth.Seat{ID: inv.ID, OrgID: inv.OrgID, Email: inv.Email}, nil
}

func (c oidcInvites) OwnerSeat(ctx context.Context, orgID uuid.UUID, email string) (*auth.Seat, error) {
	inv, err := c.invites.Live(ctx, orgID, email)
	if err != nil {
		return nil, noSeat(err)
	}
	if !inv.EmailOnly {
		return nil, nil
	}
	return &auth.Seat{ID: inv.ID, OrgID: inv.OrgID, Email: inv.Email}, nil
}

func (c oidcInvites) Claim(ctx context.Context, seat *auth.Seat, userID uuid.UUID) (bool, error) {
	if _, err := c.invites.Accept(ctx, seat.OrgID, seat.ID, userID); err != nil {
		return false, noSeat(err)
	}
	return true, nil
}

type myInvites struct{ invites *invite.Service }

func (c myInvites) ForEmail(ctx context.Context, email string) ([]auth.PendingInvite, error) {
	list, err := c.invites.PendingFor(ctx, email)
	if err != nil {
		return nil, err
	}
	out := make([]auth.PendingInvite, 0, len(list))
	for _, p := range list {
		out = append(out, auth.PendingInvite{
			ID: p.PublicID, OrgID: p.OrgPublicID, OrgName: p.OrgName, Role: string(p.Role), RoleName: p.RoleName,
			InviterName: p.InviterName, ExpiresAt: p.ExpiresAt,
		})
	}
	return out, nil
}

func (c myInvites) Accept(ctx context.Context, publicID string, userID uuid.UUID) (uuid.UUID, error) {
	return c.invites.AcceptByPublicID(ctx, publicID, userID)
}

// NOTE: an invite that is gone, used, expired or for another email is no seat to claim, not a failure.
func noSeat(err error) error {
	if invite.IsNotFoundError(err) || invite.IsNotUsableError(err) || invite.IsEmailMismatchError(err) {
		return nil
	}
	return err
}

type orgOwners interface {
	Add(ctx context.Context, orgID, userID uuid.UUID, role member.Role) (*member.Membership, error)
}

func ownNewOrg(ctx context.Context, members orgOwners, o *org.Org) error {
	if !o.CreatedBy.Valid {
		return nil
	}
	_, err := members.Add(ctx, o.ID, o.CreatedBy.UUID, member.RoleOwner)
	return err
}

type systemOrgID struct{ orgs *org.Service }

func (s systemOrgID) SystemOrgID(ctx context.Context) (uuid.UUID, error) {
	o, err := s.orgs.System(ctx)
	if org.IsNotFoundError(err) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	return o.ID, nil
}

type adminRefs struct{ publicIDs }

func (r adminRefs) ProjectPublicID(ctx context.Context, id uuid.UUID) (string, error) {
	p, err := r.project(ctx, id)
	if err != nil {
		return "", err
	}
	return p.PublicID, nil
}

func (r adminRefs) SubjectName(ctx context.Context, sub limits.Subject) (string, error) {
	switch sub.Kind {
	case limits.SubjectOrg:
		o, err := r.orgs.Get(tenant.WithOrg(ctx, sub.ID), sub.ID)
		if err != nil {
			return "", err
		}
		return o.Name, nil
	case limits.SubjectUser:
		u, err := r.users.ByID(ctx, sub.ID)
		if err != nil {
			return "", err
		}
		return u.Email, nil
	}
	p, err := r.project(ctx, sub.ID)
	if err != nil {
		return "", err
	}
	return p.Name, nil
}

// NOTE: a project id reads only in its org's scope, so this tries each org; it serves the operator's limit listing alone.
func (r adminRefs) project(ctx context.Context, id uuid.UUID) (*project.Project, error) {
	orgIDs, err := r.orgs.IDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, orgID := range orgIDs {
		p, err := r.projects.Get(tenant.WithOrg(ctx, orgID), id)
		if project.IsNotFoundError(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return p, nil
	}
	return nil, &project.NotFoundError{ID: id.String()}
}

func limitsConfig(cfg config.Config) limits.Config {
	return limits.Config{Cloud: cfg.Mode == config.ModeCloud, Contact: cfg.Compliance.ContactEmail}
}

type customRoles struct{ roles *role.Service }

func (c customRoles) Role(ctx context.Context, orgID, roleID uuid.UUID) (member.CustomRole, error) {
	return asCustomRole(c.roles.Get(ctx, orgID, roleID))
}

func (c customRoles) HoldRole(ctx context.Context, orgID, roleID uuid.UUID) (member.CustomRole, error) {
	return asCustomRole(c.roles.Hold(ctx, orgID, roleID))
}

func asCustomRole(r *role.Role, err error) (member.CustomRole, error) {
	if err != nil {
		return member.CustomRole{}, err
	}
	return member.CustomRole{PublicID: r.PublicID, Name: r.Name, Permissions: r.Permissions}, nil
}

type orgMemberRoles struct{ members *member.Service }

func (r orgMemberRoles) Roles(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]string, error) {
	ms, err := r.members.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	roles := make(map[uuid.UUID]string, len(ms))
	for _, m := range ms {
		roles[m.OrgID] = string(m.Role)
	}
	return roles, nil
}
