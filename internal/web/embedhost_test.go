package web_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"altalune.id/oagent/internal/web"
)

func named(name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Served-By", name) })
}

type pages struct{}

func (pages) Register(mux *http.ServeMux) { mux.Handle("GET /login", named("page")) }

func servedBy(h http.Handler, host, path string) (int, string) {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Header().Get("X-Served-By")
}

func embedServer(embedHost, basePath string) http.Handler {
	return web.NewServer(web.ServerOpts{
		APIHandler: named("rpc"), DataPlane: named("data"), Console: named("console"), MCPHandler: named("mcp"),
		Widget: named("widget"), Embed: named("embed"), Routes: []web.Registrar{pages{}},
		EmbedHost: embedHost, BasePath: basePath,
	})
}

func TestEmbedHost_ServesOnlyTheWidget(t *testing.T) {
	for _, base := range []string{"", "/oagent"} {
		h := embedServer("chat.example.com", base)
		for path, by := range map[string]string{
			"/embed/abc": "embed", "/widget/v1/loader.js": "widget", "/api/v1/widget/abc/config": "data",
		} {
			code, got := servedBy(h, "Chat.Example.com", base+path)
			assert.Equal(t, http.StatusOK, code, base+path)
			assert.Equal(t, by, got, base+path)
		}
		for _, path := range []string{
			"/", "/login", "/console/", "/api/oagent.v1.Org/Get", "/api/v1/agents/a/runs", "/api/v1/widget-tokens", "/mcp", "/static/app.css", "/embed", "/widget",
		} {
			code, got := servedBy(h, "chat.example.com", base+path)
			assert.Equal(t, http.StatusNotFound, code, base+path)
			assert.Empty(t, got, base+path)
		}
	}
}

func TestEmbedHost_OtherHostsDoNotServeTheEmbedPage(t *testing.T) {
	h := embedServer("chat.example.com", "")
	code, by := servedBy(h, "app.example.com", "/embed/abc")
	assert.Equal(t, http.StatusNotFound, code)
	assert.Empty(t, by)
	for path, want := range map[string]string{"/widget/v1/loader.js": "widget", "/api/v1/widget/abc/config": "data", "/login": "page"} {
		_, got := servedBy(h, "app.example.com", path)
		assert.Equal(t, want, got, path)
	}
}

func TestEmbedHost_UnsetServesEverythingOnOneHost(t *testing.T) {
	h := embedServer("", "")
	for path, want := range map[string]string{"/embed/abc": "embed", "/widget/v1/loader.js": "widget", "/login": "page", "/console/": "console"} {
		_, got := servedBy(h, "app.example.com", path)
		assert.Equal(t, want, got, path)
	}
}

func TestWidgetPages_LeaveTheAppsFrameProtection(t *testing.T) {
	h := embedServer("", "")
	for _, path := range []string{"/login", "/console/"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, "DENY", w.Header().Get("X-Frame-Options"), path)
		assert.Equal(t, "frame-ancestors 'none'", w.Header().Get("Content-Security-Policy"), path)
	}
}

func TestEmbedHost_ATrailingDotAndADefaultPortNameTheSameHost(t *testing.T) {
	for _, configured := range []string{"chat.example.com", "chat.example.com:443", "Chat.Example.com."} {
		h := embedServer(configured, "")
		for _, sent := range []string{"chat.example.com", "chat.example.com.", "chat.example.com:443", "chat.example.com.:80"} {
			code, by := servedBy(h, sent, "/embed/abc")
			assert.Equal(t, http.StatusOK, code, "%s as %s", configured, sent)
			assert.Equal(t, "embed", by, "%s as %s", configured, sent)
			code, _ = servedBy(h, sent, "/login")
			assert.Equal(t, http.StatusNotFound, code, "%s as %s", configured, sent)
		}
		_, by := servedBy(h, "chat.example.com:8443", "/login")
		assert.Equal(t, "page", by, "%s: another port is another host", configured)
	}
}
