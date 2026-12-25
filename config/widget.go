package config

import (
	"net/url"
	"slices"
	"strings"

	"altalune.id/oagent/weburl"
)

// WidgetConfig configures the chat widget websites embed.
type WidgetConfig struct {
	// EmbedHost is the host[:port] that serves the iframe page and nothing of the app.
	EmbedHost string `yaml:"embedHost" mapstructure:"embedHost" validate:"omitempty,hostname_rfc1123|hostname_port"`
	// ScriptURL is the public address of loader.js when a separate host serves the widget's scripts.
	ScriptURL string `yaml:"scriptURL" mapstructure:"scriptURL"`
}

func (c *Config) validateWidget() error {
	if err := c.validateScriptURL(); err != nil {
		return err
	}
	return c.validateEmbedHost()
}

func (c *Config) validateScriptURL() error {
	raw := c.Widget.ScriptURL
	if raw == "" {
		return nil
	}
	u, ok := loaderAccepts(raw)
	if !ok || !strings.HasSuffix(u.Path, "/loader.js") || strings.ContainsAny(raw, "?#") {
		const reason = "must be the address of loader.js, over https or http on localhost, with no credentials, query or fragment"
		return &InvalidSettingError{Key: "widget.scriptURL", Reason: reason}
	}
	if _, ok := loaderAccepts(c.HTTP.BaseURL); !ok {
		return &InvalidSettingError{Key: "http.baseURL", Reason: "must use https, or http on localhost, when widget.scriptURL is set"}
	}
	return nil
}

// SECURITY: mirrors the loader, which runs scripts and takes data-api over https or loopback http only.
func loaderAccepts(raw string) (*url.URL, bool) {
	checked, reason := weburl.Check(raw, true)
	if reason != "" || checked != raw {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, false
	}
	return u, u.Scheme == "https" || slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, strings.ToLower(u.Hostname()))
}

// SECURITY: a shared host would leave the app answering only the widget's paths.
func (c *Config) validateEmbedHost() error {
	if c.Widget.EmbedHost == "" {
		return nil
	}
	if name := weburl.HostName(c.Widget.EmbedHost); name == "" || strings.HasPrefix(name, ":") {
		return &InvalidSettingError{Key: "widget.embedHost", Reason: "has no host name"}
	}
	if u, err := url.Parse(c.HTTP.BaseURL); err == nil && weburl.HostName(u.Host) == weburl.HostName(c.Widget.EmbedHost) {
		return &InvalidSettingError{Key: "widget.embedHost", Reason: "must not be the host of http.baseURL"}
	}
	return nil
}
