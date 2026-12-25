package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_WidgetDefaults(t *testing.T) {
	assert.Empty(t, validConfig(t).Widget.EmbedHost)
}

func TestLoad_WidgetFromEnv(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("OAGENT_WIDGET_EMBED_HOST", "chat.example.com")
	c, err := Load(missingPath(t))
	require.NoError(t, err)
	assert.Equal(t, "chat.example.com", c.Widget.EmbedHost)
}

func TestValidate_Widget(t *testing.T) {
	for _, host := range []string{"", "chat.example.com", "chat.example.com:8443", "127.0.0.1:5151", "localhost"} {
		c := validConfig(t)
		c.Widget.EmbedHost = host
		assert.NoError(t, c.Validate(), host)
	}
	for _, host := range []string{
		"https://chat.example.com", "chat.example.com/embed", "chat.example.com; script-src *", "*.example.com", "a b", "user@chat.example.com", ":443", ":8443", ".", ".:443",
	} {
		c := validConfig(t)
		c.Widget.EmbedHost = host
		invalidSetting("widget.embedHost")(t, c.Validate())
	}
}

func TestValidate_TheEmbedHostIsNotTheAppsOwn(t *testing.T) {
	c := validConfig(t)
	c.HTTP.BaseURL = "https://app.example.com"
	c.Widget.EmbedHost = "App.Example.com"
	invalidSetting("widget.embedHost")(t, c.Validate())
	for _, same := range []string{"app.example.com:443", "app.example.com:80", "app.example.com."} {
		c.Widget.EmbedHost = same
		invalidSetting("widget.embedHost")(t, c.Validate())
	}
	c.HTTP.BaseURL = "https://App.Example.com.:443"
	c.Widget.EmbedHost = "app.example.com"
	invalidSetting("widget.embedHost")(t, c.Validate())
	c.Widget.EmbedHost = "app.example.com:8443"
	assert.NoError(t, c.Validate())
}
