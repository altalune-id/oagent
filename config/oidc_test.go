package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func oidcOn(c *Config) {
	c.OIDC.Issuer = "https://idp.example.com/"
	c.OIDC.ClientID = "oagent"
}

func TestLoad_OIDCDefaults(t *testing.T) {
	c := validConfig(t)
	assert.False(t, c.OIDC.Enabled())
	assert.Equal(t, []string{"openid", "profile", "email"}, c.OIDC.Scopes)
	assert.Equal(t, "Continue with SSO", c.OIDC.ButtonLabel)
}

func TestLoad_OIDCFromEnv(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("OAGENT_OIDC_ISSUER", "https://idp.example.com/")
	t.Setenv("OAGENT_OIDC_CLIENT_ID", "oagent")
	t.Setenv("OAGENT_OIDC_CLIENT_SECRET", "shh")
	t.Setenv("OAGENT_OIDC_SCOPES", "openid, email")
	t.Setenv("OAGENT_OIDC_BUTTON_LABEL", "Continue with Acme")
	t.Setenv("OAGENT_OIDC_ACCOUNT_URL", "https://idp.example.com/account/")
	c, err := Load(missingPath(t))
	require.NoError(t, err)
	assert.True(t, c.OIDC.Enabled())
	assert.Equal(t, "https://idp.example.com", c.OIDC.NormalizedIssuer())
	assert.Equal(t, "idp.example.com", c.OIDC.IssuerHost())
	assert.Equal(t, "https://idp.example.com/account/", c.OIDC.AccountURL)
	assert.Equal(t, "oagent", c.OIDC.ClientID)
	assert.Equal(t, "shh", c.OIDC.ClientSecret)
	assert.Equal(t, []string{"openid", "email"}, c.OIDC.Scopes)
	assert.Equal(t, "Continue with Acme", c.OIDC.ButtonLabel)
}

func TestLoad_OIDCIntegrationsFromEnv(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("OAGENT_OIDC_INTEGRATIONS_CLIENT_ID", "integrations")
	t.Setenv("OAGENT_OIDC_INTEGRATIONS_CLIENT_SECRET", "hush")
	c, err := Load(missingPath(t))
	require.NoError(t, err)
	assert.Equal(t, "integrations", c.OIDC.IntegrationsClientID)
	assert.Equal(t, "hush", c.OIDC.IntegrationsClientSecret)
}

func TestOIDCConfig_GrantClientFallsBackToConsoleClient(t *testing.T) {
	o := OIDCConfig{ClientID: "console", ClientSecret: "console-secret"}
	assert.Equal(t, "console", o.GrantClientID())
	assert.Equal(t, "console-secret", o.GrantClientSecret())

	o.IntegrationsClientSecret = "orphan"
	assert.Equal(t, "console", o.GrantClientID())
	assert.Equal(t, "console-secret", o.GrantClientSecret())
}

func TestOIDCConfig_GrantClientUsesIntegrationsPair(t *testing.T) {
	o := OIDCConfig{
		ClientID: "console", ClientSecret: "console-secret",
		IntegrationsClientID: "integrations", IntegrationsClientSecret: "integrations-secret",
	}
	assert.Equal(t, "integrations", o.GrantClientID())
	assert.Equal(t, "integrations-secret", o.GrantClientSecret())

	o.IntegrationsClientSecret = ""
	assert.Equal(t, "integrations", o.GrantClientID())
	assert.Empty(t, o.GrantClientSecret())
}

func TestValidate_IntegrationsSecretWithoutIDIsMissingSetting(t *testing.T) {
	c := validConfig(t)
	oidcOn(c)
	c.Env = EnvDevelopment
	c.OIDC.IntegrationsClientSecret = "hush"
	err := c.Validate()
	require.Error(t, err)
	var missing *MissingSettingError
	require.ErrorAs(t, err, &missing)
	assert.Equal(t, "oidc.integrationsClientID", missing.Keys)

	c.OIDC.IntegrationsClientID = "integrations"
	assert.NoError(t, c.Validate())
}

func TestValidate_IntegrationsIDWithoutSecretIsMissingSetting(t *testing.T) {
	c := validConfig(t)
	oidcOn(c)
	c.Env = EnvDevelopment
	c.OIDC.IntegrationsClientID = "integrations"
	err := c.Validate()
	require.Error(t, err)
	var missing *MissingSettingError
	require.ErrorAs(t, err, &missing)
	assert.Equal(t, "oidc.integrationsClientSecret", missing.Keys)
}
