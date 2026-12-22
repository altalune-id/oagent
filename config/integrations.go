package config

import (
	"net/url"
	"strings"
)

// IntegrationsConfig holds the URL of each first-party catalog listing; an empty URL hides the listing.
type IntegrationsConfig struct {
	Yasaku IntegrationConfig `yaml:"yasaku" mapstructure:"yasaku"`
}

// IntegrationConfig is one listing's MCP endpoint; the URL overrides the built-in default and an empty value hides the listing.
type IntegrationConfig struct {
	URL string `yaml:"url" mapstructure:"url" validate:"omitempty,http_url"`
}

func (c *Config) validateIntegrations() error {
	const key = "integrations.yasaku.url"
	raw := c.Integrations.Yasaku.URL
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return &InvalidSettingError{Key: key, Reason: "must be an absolute http(s) URL"}
	case strings.Contains(raw, "#"):
		return &InvalidSettingError{Key: key, Reason: "must not carry a fragment"}
	case u.RawQuery != "" || u.ForceQuery:
		return &InvalidSettingError{Key: key, Reason: "must not carry a query"}
	case c.Env.IsProduction() && u.Scheme != "https":
		return &InvalidSettingError{Key: key, Reason: "must use https in production"}
	}
	return nil
}
