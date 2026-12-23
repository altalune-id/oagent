package boot

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/config"
	"altalune.id/oagent/httpclient"
	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/integration"
	"altalune.id/oagent/internal/kernel"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/org/role"
	"altalune.id/oagent/internal/user"
)

const grantResourceTimeout = 10 * time.Second

// NOTE: nil without oidc.issuer; callers must keep a nil result out of interface-typed ports.
func buildOAuthGrants(k kernel.Kernel, cfg config.Config, svcs *Services) *oauthgrant.Service {
	if !cfg.OIDC.Enabled() {
		return nil
	}
	return newOAuthGrants(k, cfg, svcs, providerClient(), grantResourceClient(cfg))
}

func grantResourceClient(cfg config.Config) *http.Client {
	return httpclient.New(
		httpclient.WithTimeout(grantResourceTimeout), httpclient.WithoutRedirects(),
		httpclient.WithAllowPrivateHosts(!cfg.Env.IsProduction()),
	)
}

func newOAuthGrants(k kernel.Kernel, cfg config.Config, svcs *Services, issuer, resource *http.Client) *oauthgrant.Service {
	return oauthgrant.NewService(
		oauthgrant.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix), db.NewTransactor(k.Pool), k.Reporter.Unexpected,
		oauthgrant.Config{
			Issuer:         cfg.OIDC.Issuer,
			ClientID:       cfg.OIDC.GrantClientID(),
			ClientSecret:   cfg.OIDC.GrantClientSecret(),
			RedirectURI:    publicBase(cfg.HTTP) + oauthgrant.CallbackPath,
			Headroom:       cfg.Run.TurnTimeout + time.Minute,
			HTTPClient:     issuer,
			ResourceClient: resource,
		}).
		WithSealer(svcs.Sealer).
		WithAccess(grantAccess{members: svcs.Members}).
		WithIdentity(grantIdentity{users: svcs.Users}).
		WithOutbox(svcs.Outbox).
		WithLogger(orDiscard(k.Log))
}

func integrationCatalog(cfg config.Config, svcs *Services) *integration.StaticCatalog {
	if svcs.OAuthGrants == nil {
		return integration.NewStaticCatalog(nil)
	}
	return integration.NewStaticCatalog(map[string]string{"yasaku": cfg.Integrations.Yasaku.URL})
}

// NOTE: grants stays an untyped nil without a grant service; a typed nil would pass the port's nil check and panic.
func buildIntegrations(cfg config.Config, svcs *Services, uow db.Transactor, unexpected apperror.UnexpectedFunc) *integration.Service {
	var grants integration.Grants
	if svcs.OAuthGrants != nil {
		grants = svcs.OAuthGrants
	}
	return integration.NewService(integrationCatalog(cfg, svcs), svcs.MCPServers, grants, uow, unexpected)
}

// NOTE: nothing is set without a grant service, so every port keeps an untyped nil.
func wireGrants(
	g *oauthgrant.Service, servers *mcpserver.Service, roles *role.Service, integrations *integration.Service,
	channels *channel.Service, channelStore channel.Store, registrar channel.Registrar,
) {
	if g == nil {
		return
	}
	servers.WithGrants(g)
	roles.WithGrants(g)
	channels.WithGrants(g)
	g.WithFinisher(oauthgrant.TargetMCPServer, integrations)
	g.WithFinisher(oauthgrant.TargetChannelConnection, channels)
	g.WithReleaser(oauthgrant.TargetChannelConnection, channel.NewReleaser(channelStore, registrar))
}

type grantAccess struct{ members *member.Service }

func (a grantAccess) PermissionsIn(ctx context.Context, orgID, userID uuid.UUID) ([]string, error) {
	return a.members.PermissionsIn(ctx, orgID, userID)
}

func (a grantAccess) Permissions(ctx context.Context, orgID, userID uuid.UUID) ([]string, error) {
	m, err := a.members.Find(ctx, orgID, userID)
	if member.IsNotFoundError(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return a.members.PermissionsOf(ctx, m)
}

type grantIdentity struct{ users *user.Service }

func (i grantIdentity) IDP(ctx context.Context, userID uuid.UUID) (issuer, subject string, err error) {
	u, err := i.users.ByID(ctx, userID)
	if err != nil {
		return "", "", err
	}
	return u.IDPIssuer, u.IDPSubject, nil
}

type integrationPeople struct{ users *user.Service }

func (p integrationPeople) Person(ctx context.Context, userID uuid.UUID) (publicID, name, email string, err error) {
	u, err := p.users.ByID(ctx, userID)
	if err != nil {
		return "", "", "", err
	}
	return u.PublicID, u.Name, u.Email, nil
}
