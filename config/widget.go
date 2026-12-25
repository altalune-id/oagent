package config

import (
	"net/url"
	"strings"

	"altalune.id/oagent/weburl"
)

// WidgetConfig configures the chat widget websites embed.
type WidgetConfig struct {
	// EmbedHost is the host[:port] that serves the iframe page and nothing of the app.
	EmbedHost string `yaml:"embedHost" mapstructure:"embedHost" validate:"omitempty,hostname_rfc1123|hostname_port"`
}

// SECURITY: a shared host would leave the app answering only the widget's paths.
func (c *Config) validateWidget() error {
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
