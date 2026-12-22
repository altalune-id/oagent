package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_IntegrationsDefaults(t *testing.T) {
	c := validConfig(t)
	assert.Equal(t, "https://yasaku.altalune.id/mcp", c.Integrations.Yasaku.URL)
}

func TestLoad_IntegrationsEmptyOverrideHidesTheListing(t *testing.T) {
	setRequiredEnv(t)
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("integrations:\n  yasaku:\n    url: \"\"\n"), 0o600))
	c, err := Load(path)
	require.NoError(t, err)
	assert.Empty(t, c.Integrations.Yasaku.URL)
}

func TestLoad_IntegrationsFromEnv(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("OAGENT_INTEGRATIONS_YASAKU_URL", "https://yasaku.example.com/mcp")
	c, err := Load(missingPath(t))
	require.NoError(t, err)
	assert.Equal(t, "https://yasaku.example.com/mcp", c.Integrations.Yasaku.URL)
}

func TestValidate_Integrations(t *testing.T) {
	for name, tc := range map[string]struct {
		env  Env
		url  string
		want bool
	}{
		"empty hides the listing":         {EnvProduction, "", true},
		"https in production":             {EnvProduction, "https://yasaku.example.com/mcp", true},
		"fragment refused":                {EnvProduction, "https://yasaku.example.com/mcp#x", false},
		"query refused":                   {EnvProduction, "https://yasaku.example.com/mcp?a=b", false},
		"empty query marker refused":      {EnvProduction, "https://yasaku.example.com/mcp?", false},
		"http refused in production":      {EnvProduction, "http://yasaku.example.com/mcp", false},
		"http allowed in development":     {EnvDevelopment, "http://localhost:8080/mcp", true},
		"fragment refused in development": {EnvDevelopment, "http://localhost:8080/mcp#x", false},
	} {
		t.Run(name, func(t *testing.T) {
			c := validConfig(t)
			if tc.env == EnvDevelopment {
				devConsole(c)
			}
			c.Integrations.Yasaku.URL = tc.url
			err := c.Validate()
			if tc.want {
				assert.NoError(t, err)
				return
			}
			invalidSetting("integrations.yasaku.url")(t, err)
		})
	}
}
