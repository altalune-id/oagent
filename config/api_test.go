package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_APIAudienceFromEnv(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("OAGENT_API_AUDIENCE", "https://x.example.com/api")
	t.Setenv("OAGENT_API_AUDIENCE_OVERRIDE", "true")
	t.Setenv("OAGENT_OIDC_CLI_CLIENT_ID", "cli")
	c, err := Load(missingPath(t))
	require.NoError(t, err)
	assert.Equal(t, "https://x.example.com/api", c.API.Audience)
	assert.True(t, c.API.AudienceOverride)
	assert.Equal(t, "cli", c.OIDC.CLIClientID)
}

func TestMountedAPI(t *testing.T) {
	assert.Equal(t, "https://oagent.example.com/api", MountedAPI(HTTPConfig{BaseURL: "https://oagent.example.com/"}))
	assert.Equal(t, "https://oagent.example.com/oagent/api", MountedAPI(HTTPConfig{BaseURL: "https://oagent.example.com", BasePath: "/oagent/"}))
	assert.Empty(t, MountedAPI(HTTPConfig{}))
}

func TestValidate_API(t *testing.T) {
	rows := []struct {
		name   string
		mutate func(c *Config)
		reason string
	}{
		{"defaults", func(c *Config) {}, ""},
		{"relative url", func(c *Config) { c.API.Audience, c.API.AudienceOverride = "/api", true }, "must be an absolute http(s) URL"},
		{"fragment", func(c *Config) { c.API.Audience, c.API.AudienceOverride = "https://proxy.example.com/api#x", true }, "must not carry a fragment"},
		{"mismatch without override", func(c *Config) { c.API.Audience = "https://oagent.exmple.com/api" }, "must equal http.baseURL + http.basePath + /api; set api.audienceOverride behind a proxy that changes the public URL"},
		{"mismatch with override", func(c *Config) {
			c.API.Audience, c.API.AudienceOverride = "https://proxy.example.com/api", true
		}, ""},
		{"equal to mcp.audience", func(c *Config) {
			c.API.Audience, c.API.AudienceOverride = "https://proxy.example.com/x", true
			c.MCP.Audience, c.MCP.AudienceOverride = "https://proxy.example.com/x", true
		}, "must differ from mcp.audience"},
		{"equal to the mounted mcp url", func(c *Config) {
			c.API.Audience, c.API.AudienceOverride = "https://oagent.example.com/mcp", true
		}, "must differ from mcp.audience"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			c := validConfig(t)
			oidcOn(c)
			r.mutate(c)
			err := c.Validate()
			if r.reason == "" {
				require.NoError(t, err)
				return
			}
			var is *InvalidSettingError
			require.ErrorAs(t, err, &is)
			assert.Equal(t, "api.audience", is.Key)
			assert.Equal(t, r.reason, is.Reason)
		})
	}

	t.Run("no issuer ignores a bad value", func(t *testing.T) {
		c := validConfig(t)
		c.API.Audience = "nope"
		require.NoError(t, c.Validate())
	})
}
