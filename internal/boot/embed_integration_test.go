//go:build integration

package boot

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/widget"
)

const embedHostName = "chat.example.com"

func TestEmbed_TheBootedSurfaceFollowsTheEmbedHost(t *testing.T) {
	for _, tc := range []struct {
		name, embedHost string
		cloud           bool
		onEmbed, onApp  int
	}{
		{name: "with an embed host", embedHost: embedHostName, onEmbed: http.StatusOK, onApp: http.StatusNotFound},
		{name: "cloud with an embed host", embedHost: embedHostName, cloud: true, onEmbed: http.StatusOK, onApp: http.StatusNotFound},
		{name: "cloud without one", cloud: true, onEmbed: http.StatusForbidden, onApp: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configure := func(cfg *config.Config) {
				cfg.Widget.EmbedHost = tc.embedHost
				if tc.cloud {
					cfg.Mode = config.ModeCloud
					cfg.Auth.Password.Enabled = new(true)
				}
			}
			f := startAPIFixture(t, nil, configure)
			g := newGrantScope(t, f)
			w, err := f.svcs.Widgets.Create(g.ctx, publishedWidgetAgent(t, g, 10), widget.Settings{
				Name: "Help", AllowSigned: true, Enabled: true, AllowedOrigins: []string{"https://shop.example"},
			})
			require.NoError(t, err)
			cfg := devLocalConfig()
			configure(&cfg)
			h := buildHTTPHandler(withEmbed(httpSurfaces{}, cfg, f.svcs, limiters{}, nil))
			status := func(host string) int {
				r := httptest.NewRequest(http.MethodGet, "/embed/"+w.PublicID, nil)
				r.Host = host
				r.Header.Set("Sec-Fetch-Dest", "iframe")
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				return rec.Code
			}
			assert.Equal(t, tc.onEmbed, status(embedHostName), "embed host")
			assert.Equal(t, tc.onApp, status("app.example.com"), "app host")
		})
	}
}
