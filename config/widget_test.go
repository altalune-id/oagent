package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_WidgetDefaults(t *testing.T) {
	assert.Empty(t, validConfig(t).Widget.EmbedHost)
	assert.Empty(t, validConfig(t).Widget.ScriptURL)
}

func TestLoad_WidgetFromEnv(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("OAGENT_WIDGET_EMBED_HOST", "chat.example.com")
	c, err := Load(missingPath(t))
	require.NoError(t, err)
	assert.Equal(t, "chat.example.com", c.Widget.EmbedHost)
}

func TestLoad_WidgetScriptURLFromEnv(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("OAGENT_HTTP_BASE_URL", "https://app.example.com")
	t.Setenv("OAGENT_WIDGET_SCRIPT_URL", "https://scripts.example.com/widget/v1/loader.js")
	c, err := Load(missingPath(t))
	require.NoError(t, err)
	assert.Equal(t, "https://scripts.example.com/widget/v1/loader.js", c.Widget.ScriptURL)
}

func TestValidate_WidgetScriptURL(t *testing.T) {
	for _, raw := range []string{
		"https://scripts.example.com/oagent/widget/v1/loader.js", "https://scripts.example.com:8443/loader.js",
		"http://localhost:8080/loader.js", "http://127.0.0.1/loader.js", "http://[::1]:9/loader.js",
	} {
		c := validConfig(t)
		c.HTTP.BaseURL = "https://app.example.com"
		c.Widget.ScriptURL = raw
		assert.NoError(t, c.Validate(), raw)
	}
	for _, raw := range []string{
		"http://scripts.example.com/loader.js", "http://localhost.example.com/loader.js", "ftp://localhost/loader.js",
		"//scripts.example.com/loader.js", "/widget/v1/loader.js", "https:///loader.js", "https://:443/loader.js",
		"https://user:pass@scripts.example.com/loader.js", "https://scripts.example.com/", "https://scripts.example.com/inline.js",
		"https://scripts.example.com/myloader.js", "https://scripts.example.com/loader.js?v=1", "https://scripts.example.com/loader.js#a",
		"https://scripts.example.com/x?/loader.js", " https://scripts.example.com/loader.js",
	} {
		c := validConfig(t)
		c.HTTP.BaseURL = "https://app.example.com"
		c.Widget.ScriptURL = raw
		invalidSetting("widget.scriptURL")(t, c.Validate())
	}
}

func TestValidate_TheScriptURLNeedsAServerTheLoaderAccepts(t *testing.T) {
	c := validConfig(t)
	c.Widget.ScriptURL = "https://scripts.example.com/loader.js"
	for _, base := range []string{"https://app.example.com", "http://localhost:5650", "http://127.0.0.1:5650", "http://[::1]:5650"} {
		c.HTTP.BaseURL = base
		assert.NoError(t, c.Validate(), base)
	}
	for _, embed := range []string{"", "chat.example.com"} {
		c.HTTP.BaseURL, c.Widget.EmbedHost = "http://app.example.com", embed
		invalidSetting("http.baseURL")(t, c.Validate())
	}
	c.Widget.ScriptURL, c.Widget.EmbedHost = "", ""
	assert.NoError(t, c.Validate())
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
