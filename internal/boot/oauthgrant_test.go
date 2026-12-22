package boot

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/channel/openwa"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/mailer"
)

func grantsConfig() config.Config {
	cfg := devLocalConfig()
	cfg.OIDC = config.OIDCConfig{Issuer: "https://othra.example.com/p/apps", ClientID: "oagent-web", ClientSecret: "s"}
	cfg.Integrations.Yasaku.URL = "https://yasaku.example.com/mcp"
	return cfg
}

func TestBuildServices_UnconfiguredWiresNoGrants(t *testing.T) {
	cfg := devLocalConfig()
	svcs := buildServices(authKernel(t, nil), cfg)

	assert.Nil(t, svcs.OAuthGrants)
	require.NotNil(t, svcs.Integrations)
	assert.True(t, memberEffects(cfg, svcs).Grants == nil, "an unset grants service must be an untyped nil on the member effects")
	assert.Empty(t, integrationCatalog(cfg, svcs).Listings())
}

type noEffect struct{}

func (noEffect) DeleteByUser(context.Context, uuid.UUID) error                       { return nil }
func (noEffect) RevokePersonalOf(context.Context, uuid.UUID, uuid.UUID) (int, error) { return 0, nil }
func (noEffect) Contact(context.Context, uuid.UUID) (string, string, error) {
	return "a@example.com", "A", nil
}
func (noEffect) Name(context.Context, uuid.UUID) (string, error)            { return "Acme", nil }
func (noEffect) Enqueue(context.Context, mailer.Message) (uuid.UUID, error) { return uuid.New(), nil }

func TestBuildServices_UnconfiguredBootsAndRemovesAMember(t *testing.T) {
	cfg := devLocalConfig()
	svcs := buildServices(authKernel(t, nil), cfg)
	eff := memberEffects(cfg, svcs)
	eff.Sessions, eff.Keys, eff.People, eff.Orgs, eff.Mail = noEffect{}, noEffect{}, noEffect{}, noEffect{}, noEffect{}

	store := &fakes.MemberStore{}
	members := member.NewService(store, fakes.Transactor{}, testUnexpected()).WithEffects(eff)
	orgID, owner, gone := uuid.New(), uuid.New(), uuid.New()
	_, err := members.Add(context.Background(), orgID, owner, member.RoleOwner)
	require.NoError(t, err)
	_, err = members.Add(context.Background(), orgID, gone, member.RoleMember)
	require.NoError(t, err)

	require.NotPanics(t, func() {
		require.NoError(t, members.Remove(context.Background(), member.Requester{UserID: owner}, orgID, gone))
	})
}

func TestBuildServices_ConfiguredWiresGrantsAndCatalog(t *testing.T) {
	cfg := grantsConfig()
	svcs := buildServices(authKernel(t, nil), cfg)

	require.NotNil(t, svcs.OAuthGrants)
	assert.True(t, memberEffects(cfg, svcs).Grants != nil)
	require.Len(t, integrationCatalog(cfg, svcs).Listings(), 1)
	assert.Equal(t, "https://yasaku.example.com/mcp", integrationCatalog(cfg, svcs).Listings()[0].URL)
}

func TestBuildServices_IssuerAloneOffersTheDefaultYasakuListing(t *testing.T) {
	t.Setenv("OAGENT_POSTGRES_DSN", "postgres://localhost/db")
	t.Setenv("OAGENT_HTTP_STATE_SECRET", strings.Repeat("a", 32))
	t.Setenv("OAGENT_SECRETS_ENCRYPTION_KEY", strings.Repeat("00", 32))
	t.Setenv("OAGENT_MAIL_DRIVER", "smtp")
	t.Setenv("OAGENT_MAIL_FROM", "oagent@example.com")
	t.Setenv("OAGENT_MAIL_SMTP_HOST", "smtp.example.com")
	t.Setenv("OAGENT_HTTP_BASE_URL", "https://oagent.example.com")
	loaded, err := config.Load(filepath.Join(t.TempDir(), "none.yaml"))
	require.NoError(t, err)
	cfg := grantsConfig()
	cfg.Integrations = loaded.Integrations
	svcs := buildServices(authKernel(t, nil), cfg)

	require.Len(t, integrationCatalog(cfg, svcs).Listings(), 1)
	assert.Equal(t, "https://yasaku.altalune.id/mcp", integrationCatalog(cfg, svcs).Listings()[0].URL)
}

func TestBuildServices_IssuerWithoutListingURLHasAnEmptyCatalog(t *testing.T) {
	cfg := grantsConfig()
	cfg.Integrations.Yasaku.URL = ""
	svcs := buildServices(authKernel(t, nil), cfg)

	assert.NotNil(t, svcs.OAuthGrants, "grants already connected must keep refreshing")
	assert.Empty(t, integrationCatalog(cfg, svcs).Listings())
}

func TestWireGrants_NilLeavesChannelPortsUnset(t *testing.T) {
	svcs := buildServices(authKernel(t, nil), devLocalConfig())
	require.Nil(t, svcs.OAuthGrants)

	wireGrants(nil, svcs.MCPServers, svcs.Roles, svcs.Integrations, svcs.Channels, svcs.ChannelStore, openwa.New(true))

	assert.False(t, svcs.Channels.TokenConnect(), "no grants without OIDC, so no sign-in")
	c := &channel.Connection{CredentialKind: channel.CredentialToken}
	var view *oauthgrant.View
	var err error
	require.NotPanics(t, func() { view, err = svcs.Channels.GrantView(context.Background(), c) })
	require.NoError(t, err)
	assert.Nil(t, view)
}
