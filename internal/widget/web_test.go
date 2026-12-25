package widget_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/ratelimit/memory"
	"altalune.id/oagent/internal/web/middleware"
	"altalune.id/oagent/internal/widget"
)

const embedHost = "chat.example.com"

func embedPage(f *fixture, edit func(*widget.WebOpts)) http.Handler {
	opts := widget.WebOpts{Service: f.svc, EmbedHost: embedHost, Script: "/widget/v1/inline.js?v=abc"}
	if edit != nil {
		edit(&opts)
	}
	return middleware.SecurityHeaders(widget.NewWeb(opts))
}

func visit(h http.Handler, key, dest string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/"+key, nil)
	if dest != "" {
		r.Header.Set("Sec-Fetch-Dest", dest)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

var nonceOf = regexp.MustCompile(`'nonce-([A-Za-z0-9_-]{22})'`)

func TestEmbedPage_SendsItsWholePolicy(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, func(s *widget.Settings) {
		s.AllowedOrigins = []string{origin, "http://localhost:8080"}
		s.Config.LogoURL = "https://cdn.example.com/a/logo.png?size=2"
	})

	got := visit(embedPage(f, nil), w.PublicID, "iframe")

	require.Equal(t, http.StatusOK, got.Code, got.Body.String())
	csp := got.Header().Get("Content-Security-Policy")
	nonce := nonceOf.FindStringSubmatch(csp)
	require.NotNil(t, nonce, csp)
	assert.Equal(t, "default-src 'none'; script-src 'self'; style-src 'nonce-"+nonce[1]+"'; connect-src 'self'; "+
		"img-src https://cdn.example.com; base-uri 'none'; form-action 'none'; object-src 'none'; "+
		"frame-ancestors https://shop.example.com http://localhost:8080", csp)
	assert.Len(t, got.Header().Values("Content-Security-Policy"), 1)
	assert.Empty(t, got.Header().Get("X-Frame-Options"))
	assert.Equal(t, "no-store", got.Header().Get("Cache-Control"))
	assert.Equal(t, "nosniff", got.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "text/html; charset=utf-8", got.Header().Get("Content-Type"))
	body := got.Body.String()
	assert.Contains(t, body, `<style nonce="`+nonce[1]+`">`)
	assert.Equal(t, 1, strings.Count(body, "<script"))
	assert.Contains(t, body, `<script src="/widget/v1/inline.js?v=abc" defer></script>`)
	assert.Contains(t, body, `data-widget="`+w.PublicID+`"`)
	assert.Regexp(t, `data-ticket="wet_[^"]+"`, body)
	assert.Contains(t, body, `data-ttl="43200"`)
	assert.Contains(t, body, `data-origins="https://shop.example.com http://localhost:8080"`)

	assert.NotEqual(t, csp, visit(embedPage(f, nil), w.PublicID, "iframe").Header().Get("Content-Security-Policy"), "a new nonce each time")
}

func TestEmbedPage_NobodyMayFrameAWidgetWithNoSites(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, func(s *widget.Settings) { s.AllowedOrigins = nil })
	got := visit(embedPage(f, nil), w.PublicID, "iframe")
	require.Equal(t, http.StatusOK, got.Code)
	csp := got.Header().Get("Content-Security-Policy")
	assert.True(t, strings.HasSuffix(csp, "; frame-ancestors 'none'"), csp)
	assert.Contains(t, csp, "img-src 'none';")
}

func TestEmbedPage_AStoredValueCannotAddADirective(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, nil)
	for _, row := range f.store.All() {
		row.AllowedOrigins = []string{"https://a.example; script-src *", "*", origin, "https://b.example https://c.example"}
		row.Config.LogoURL = "https://logo.example;script-src/x.png"
		require.NoError(t, f.store.Update(f.ctx, row))
	}
	got := visit(embedPage(f, nil), w.PublicID, "iframe")
	require.Equal(t, http.StatusOK, got.Code)
	csp := got.Header().Get("Content-Security-Policy")
	assert.True(t, strings.HasSuffix(csp, "; frame-ancestors "+origin), csp)
	assert.Contains(t, csp, "img-src 'none';")
	assert.Equal(t, 1, strings.Count(csp, "script-src"))
}

func TestEmbedPage_TheDirectLinkNeedsTheSwitchAndAnEmbedHost(t *testing.T) {
	cases := map[string]struct {
		direct, cloud bool
		host, dest    string
		want          int
	}{
		"in a frame":                 {host: embedHost, dest: "iframe", want: http.StatusOK},
		"in a frame, one host":       {dest: "iframe", want: http.StatusOK},
		"opened, switch off":         {host: embedHost, dest: "document", want: http.StatusForbidden},
		"opened, no header":          {host: embedHost, want: http.StatusForbidden},
		"opened, switch on":          {direct: true, host: embedHost, dest: "document", want: http.StatusOK},
		"opened, no embed host":      {direct: true, dest: "document", want: http.StatusForbidden},
		"cloud with no embed host":   {cloud: true, direct: true, dest: "iframe", want: http.StatusForbidden},
		"cloud with an embed host":   {cloud: true, host: embedHost, dest: "iframe", want: http.StatusOK},
		"a fetch":                    {host: embedHost, dest: "empty", want: http.StatusForbidden},
		"a fetch with the switch on": {direct: true, host: embedHost, dest: "empty", want: http.StatusOK},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(true)
			w := openWidget(t, f, func(s *widget.Settings) { s.DirectLink = tc.direct })
			got := visit(embedPage(f, func(o *widget.WebOpts) { o.EmbedHost, o.Cloud = tc.host, tc.cloud }), w.PublicID, tc.dest)
			assert.Equal(t, tc.want, got.Code, got.Body.String())
			if tc.want != http.StatusOK {
				assert.NotContains(t, got.Body.String(), "wet_")
				assert.Equal(t, "DENY", got.Header().Get("X-Frame-Options"))
			}
		})
	}
}

func TestEmbedPage_AnUnservableWidgetIsNotFound(t *testing.T) {
	f := newFixture(true)
	off := openWidget(t, f, func(s *widget.Settings) { s.Enabled = false })
	h := embedPage(f, nil)
	for _, key := range []string{off.PublicID, "abcdefghijklmnopqrstu", "nope", "a/b", ""} {
		got := visit(h, key, "iframe")
		assert.Equal(t, http.StatusNotFound, got.Code, key)
		assert.NotContains(t, got.Body.String(), "wet_", key)
	}
	other := newFixture(true)
	w := openWidget(t, other, nil)
	other.svc.WithSigningSecret("")
	assert.Equal(t, http.StatusNotFound, visit(embedPage(other, nil), w.PublicID, "iframe").Code)
}

func TestEmbedPage_IsLimitedPerAddress(t *testing.T) {
	f := newFixture(true)
	h := embedPage(f, func(o *widget.WebOpts) { o.Limiter = memory.New(10) })
	var last *httptest.ResponseRecorder
	for range widget.Limits().ConfigIP.Burst + 1 {
		last = visit(h, uuid.NewString()[:21], "iframe")
	}
	assert.Equal(t, http.StatusTooManyRequests, last.Code)
	assert.NotEmpty(t, last.Header().Get("Retry-After"))
}
