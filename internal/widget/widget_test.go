package widget_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/widget"
)

func newWidget(s widget.Settings) (*widget.Widget, error) {
	return widget.New(widget.AgentRef{ID: uuid.New(), OrgID: uuid.New(), ProjectID: uuid.New()}, s, time.Now())
}

func TestNew_AllowedOrigins(t *testing.T) {
	for _, origin := range []string{
		"https://shop.example.com", "https://example.com:8443", "https://a-b.example_c.com", "https://xn--bcher-kva.example",
		"https://192.0.2.10", "https://[2001:db8::1]:444", "http://localhost", "http://localhost:3000",
		"http://127.0.0.1:8080", "http://127.5.5.5", "http://[::1]:5173", "https://localhost",
	} {
		t.Run("accepts "+origin, func(t *testing.T) {
			w, err := newWidget(widget.Settings{Name: "w", AllowedOrigins: []string{origin}})
			require.NoError(t, err)
			assert.Equal(t, []string{origin}, w.AllowedOrigins)
		})
	}
	refused := map[string]widget.OriginReason{
		"http://shop.example.com":      widget.OriginHTTPSRequired,
		"http://192.0.2.10":            widget.OriginHTTPSRequired,
		"http://localhost.example.com": widget.OriginHTTPSRequired,
		"http://[2001:db8::1]":         widget.OriginHTTPSRequired,
	}
	for _, origin := range []string{
		"", "*", "null", "https://*", "https://*.example.com", "example.com", "//example.com", "ftp://example.com",
		"HTTPS://example.com", "Https://example.com", "https://Example.com", "https://example.com/",
		"https://example.com/path", "https://example.com?q=1", "https://example.com#f", "https://example.com?",
		"https://example.com;", "https://a.com;https://b.com", "https://a.com https://b.com", " https://example.com",
		"https://example.com ", "https://exa mple.com", "https://example.com\n", "https://exam\x00ple.com",
		"https://user@example.com", "https://user:pass@example.com", "https://example.com:443",
		"http://localhost:80", "https://example.com:", "https://example.com:0", "https://example.com:65536",
		"https://example.com:08443", "https://example.com:abc", "https://:8443", "https://", "https://bücher.example",
		"https://example.com.", "https://.example.com", "https://a..com", "https://%65xample.com",
		"https://example.com\\evil", "https://127.1", "https://0x7f.0.0.1", "https://2130706433", "https://01.2.3.4",
		"https://[::1", "https://::1", "https://[0:0:0:0:0:0:0:1]", "https://[::FFFF]", "https://[fe80::1%25en0]",
		"https://[::ffff:192.0.2.1]", "https://[192.0.2.1]", "https://[::1]x", "https:/example.com", "https:example.com",
		"https://a,b.com", "https://a'b.com", "https://a\"b.com", "https://<a>.com", "https://" + strings.Repeat("a", 260) + ".com",
	} {
		refused[origin] = widget.OriginFormat
	}
	for origin, reason := range refused {
		t.Run("refuses "+origin, func(t *testing.T) {
			_, err := newWidget(widget.Settings{Name: "w", AllowedOrigins: []string{origin}})
			var got *widget.InvalidOriginError
			require.ErrorAs(t, err, &got)
			assert.Equal(t, reason, got.Reason)
		})
	}
}

func TestInvalidOriginError_NamesTheEntryAndTheExpectedForm(t *testing.T) {
	for origin, want := range map[string]string{
		"https://Example.com/": "scheme, host and port",
		"http://example.com":   "must use https",
	} {
		_, err := newWidget(widget.Settings{Name: "w", AllowedOrigins: []string{origin}})
		var got *widget.InvalidOriginError
		require.ErrorAs(t, err, &got)
		message := got.ToAppError().Error()
		assert.Contains(t, message, origin)
		assert.Contains(t, message, want)
	}
}

func TestInvalidLinkError_SaysSpecialCharactersMustBeEncoded(t *testing.T) {
	assert.Contains(t, (&widget.InvalidLinkError{Field: widget.LinkPrivacy}).ToAppError().Error(), "percent-encoded")
}

func TestNew_Links(t *testing.T) {
	set := map[widget.LinkField]func(*widget.Config, string){
		widget.LinkPrivacy: func(c *widget.Config, v string) { c.PrivacyURL = v },
		widget.LinkContact: func(c *widget.Config, v string) { c.ContactURL = v },
		widget.LinkSignIn:  func(c *widget.Config, v string) { c.SignInURL = v },
		widget.LinkLogo:    func(c *widget.Config, v string) { c.LogoURL = v },
	}
	for field, apply := range set {
		ok := []string{"", "https://docs.example.com/legal/privacy_policy.html?v=2&lang=en-US;x=1#data,use", "https://example.com/privacy?lang=en#top", "https://example.com:8443/a%20b"}
		bad := []string{
			"http://example.com", "javascript:alert(1)", "data:text/html,x", "//example.com", "/privacy", "https://",
			"https://user@example.com", "https://exa mple.com", "https://example.com/\n", " https://example.com",
			"HTTPS://example.com", "https:example.com", "file:///etc/passwd", "https://example.com/a b", "https://example.com/?q=a\x7fb",
			"https://*/x", "https://a;script-src", "https://a\"b.com/", "https://a.com/');background:url(//evil", "https://a.com:99999",
			"https://a.com/\u2028", "https://a.com/\u202e", "https://a.com/\"", "https://a.com/'", "https://a.com/<x>", "https://a.com/\\x",
			"https://a.com/(x)", "https://a.com/é", "https://a.com:443/x",
		}
		if field == widget.LinkContact {
			ok = append(ok, "mailto:help@example.com")
			bad = append(bad, "mailto:", "mailto:help", "mailto:a@b.com?body=x", "mailto:a@b.com,c@d.com", "mailto:%0a@b.com", "tel:+1", "mailto:é@b.com", "mailto:a@bé.com", "mailto:a'b@c.com", "mailto:a(x)@b.com", "mailto:\"a\"@b.com", "mailto:a\u2028@b.com")
		} else {
			bad = append(bad, "mailto:help@example.com")
		}
		for _, v := range ok {
			s := widget.Settings{Name: "w"}
			apply(&s.Config, v)
			_, err := newWidget(s)
			assert.NoError(t, err, "%s %q", field, v)
		}
		for _, v := range bad {
			s := widget.Settings{Name: "w"}
			apply(&s.Config, v)
			_, err := newWidget(s)
			var got *widget.InvalidLinkError
			if assert.ErrorAs(t, err, &got, "%s %q", field, v) {
				assert.Equal(t, field, got.Field)
			}
		}
	}
}

func TestNew_AnonymousNeedsADailyCap(t *testing.T) {
	_, err := newWidget(widget.Settings{Name: "w", AllowAnonymous: true})
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, "daily_run_cap", ae.Meta()["field"])

	limit := int32(5)
	w, err := newWidget(widget.Settings{Name: "  w  ", AllowAnonymous: true, DailyRunCap: &limit})
	require.NoError(t, err)
	assert.Equal(t, "w", w.Name)
	assert.Len(t, w.PublicID, 21)
	assert.Zero(t, w.TokenEpoch)

	require.Error(t, w.Update(widget.Settings{Name: "w", AllowAnonymous: true}, time.Now()))
	assert.Equal(t, &limit, w.DailyRunCap, "a refused update changes nothing")
}

func TestConfig_Effective(t *testing.T) {
	got := widget.Config{}.Effective()
	assert.Equal(t, widget.RecommendedConfig(), got)
	zero := int32(0)
	got = widget.Config{Side: widget.SideLeft, EdgeOffset: &zero, Theme: widget.Theme{Radius: &zero, Dark: widget.Palette{Accent: "#000000"}}}.Effective()
	assert.Equal(t, widget.SideLeft, got.Side)
	assert.Zero(t, *got.EdgeOffset, "zero is a real value")
	assert.Zero(t, *got.Theme.Radius)
	assert.Equal(t, "#000000", got.Theme.Dark.Accent)
	assert.Equal(t, widget.RecommendedConfig().Theme.Dark.Surface, got.Theme.Dark.Surface)
}
