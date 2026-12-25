package boot

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/widget"
)

func TestWidgetServer_NamesTheAddressesSnippetsUse(t *testing.T) {
	for name, tc := range map[string]struct {
		base, path, embed string
		script            string
		mode              config.Mode
		want              widget.ServerInfo
	}{
		"own host": {
			base: "https://agent.example.com/", mode: config.ModeSelfhosted,
			want: widget.ServerInfo{BaseURL: "https://agent.example.com", PageEmbed: true},
		},
		"under a base path": {
			base: "https://example.com", path: "/agent/", mode: config.ModeSelfhosted,
			want: widget.ServerInfo{BaseURL: "https://example.com/agent", PageEmbed: true},
		},
		"with an embed host": {
			base: "https://app.example.com", embed: "chat.example.com", mode: config.ModeCloud,
			want: widget.ServerInfo{BaseURL: "https://chat.example.com", PageEmbed: true, DirectLink: true},
		},
		"an embed host on loopback": {
			base: "http://localhost:5150", embed: "127.0.0.1:5150", mode: config.ModeSelfhosted,
			want: widget.ServerInfo{BaseURL: "http://127.0.0.1:5150", PageEmbed: true, DirectLink: true},
		},
		"with a scripts address": {
			base: "https://app.example.com", embed: "chat.example.com", script: "https://scripts.example.com/loader.js", mode: config.ModeCloud,
			want: widget.ServerInfo{BaseURL: "https://chat.example.com", ScriptURL: "https://scripts.example.com/loader.js", PageEmbed: true, DirectLink: true},
		},
		"cloud without an embed host": {
			base: "https://app.example.com", mode: config.ModeCloud,
			want: widget.ServerInfo{BaseURL: "https://app.example.com"},
		},
		"no public address": {mode: config.ModeSelfhosted, want: widget.ServerInfo{PageEmbed: true}},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := config.Config{Mode: tc.mode}
			cfg.HTTP.BaseURL, cfg.HTTP.BasePath, cfg.Widget.EmbedHost = tc.base, tc.path, tc.embed
			cfg.Widget.ScriptURL = tc.script
			assert.Equal(t, tc.want, widgetServer(cfg))
		})
	}
}
