package config

import (
	"cmp"
	"net/url"
	"strings"
)

// MountedAPI is the public URL of the API endpoint, or empty without http.baseURL.
func MountedAPI(h HTTPConfig) string {
	if h.BaseURL == "" {
		return ""
	}
	return strings.TrimSuffix(h.BaseURL, "/") + strings.TrimSuffix(h.BasePath, "/") + "/api"
}

func (c *Config) validateAPI() error {
	if !c.OIDC.Enabled() {
		return nil
	}
	if c.API.Audience != "" {
		u, err := url.Parse(c.API.Audience)
		switch {
		case err != nil, !u.IsAbs(), u.Scheme != "http" && u.Scheme != "https", u.Host == "":
			return &InvalidSettingError{Key: "api.audience", Reason: "must be an absolute http(s) URL"}
		case strings.Contains(c.API.Audience, "#"):
			return &InvalidSettingError{Key: "api.audience", Reason: "must not carry a fragment"}
		}
		if mounted := MountedAPI(c.HTTP); !c.API.AudienceOverride && mounted != "" && c.API.Audience != mounted {
			return &InvalidSettingError{
				Key:    "api.audience",
				Reason: "must equal http.baseURL + http.basePath + /api; set api.audienceOverride behind a proxy that changes the public URL",
			}
		}
	}
	if api := cmp.Or(c.API.Audience, MountedAPI(c.HTTP)); api != "" && api == cmp.Or(c.MCP.Audience, MountedMCP(c.HTTP)) {
		return &InvalidSettingError{Key: "api.audience", Reason: "must differ from mcp.audience"}
	}
	return nil
}
