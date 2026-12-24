package controlplane

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	widgetv1 "altalune.id/oagent/gen/go/widget/v1"
	"altalune.id/oagent/internal/widget"
)

func createWidget(mutate func(*widgetv1.CreateWidgetRequest)) *widgetv1.CreateWidgetRequest {
	req := &widgetv1.CreateWidgetRequest{AgentId: goodID, Name: "Help"}
	mutate(req)
	return req
}

func widgetConfig(mutate func(*widgetv1.WidgetConfig)) *widgetv1.CreateWidgetRequest {
	return createWidget(func(r *widgetv1.CreateWidgetRequest) {
		r.Config = &widgetv1.WidgetConfig{Theme: &widgetv1.WidgetTheme{Light: &widgetv1.WidgetPalette{}, Dark: &widgetv1.WidgetPalette{}}}
		mutate(r.Config)
	})
}

func texts(mutate func(*widgetv1.WidgetTexts)) *widgetv1.CreateWidgetRequest {
	return widgetConfig(func(c *widgetv1.WidgetConfig) {
		t := &widgetv1.WidgetTexts{}
		mutate(t)
		c.Texts = map[string]*widgetv1.WidgetTexts{"en-US": t}
	})
}

func long(n int) string { return strings.Repeat("é", n) }

func TestWidgetRules_AcceptTheLimits(t *testing.T) {
	v := newTestValidator(t)
	radius, offset, limit := int32(widget.MaxRadius), int32(widget.MaxEdgeOffset), int32(widget.MaxDailyRunCap)
	for name, msg := range map[string]*widgetv1.CreateWidgetRequest{
		"texts": texts(func(x *widgetv1.WidgetTexts) {
			x.Title, x.Greeting, x.Lead = long(widget.MaxTitleLen), long(widget.MaxGreetingLen), long(widget.MaxLeadLen)
			x.Suggestions = []string{long(widget.MaxSuggestionLen), "b", "c", "d"}
		}),
		"look": widgetConfig(func(c *widgetv1.WidgetConfig) {
			c.LauncherText, c.EdgeOffset, c.Theme.Radius = long(widget.MaxLauncherTextLen), &offset, &radius
			c.Theme.Light.Accent = "#A0b1C2"
			c.PrivacyUrl = "https://" + strings.Repeat("a", widget.MaxLinkLen-8)
		}),
		"caps": createWidget(func(r *widgetv1.CreateWidgetRequest) {
			r.DailyRunCap = &limit
			for range widget.MaxOrigins {
				r.AllowedOrigins = append(r.AllowedOrigins, "https://a"+strings.Repeat("b", len(r.AllowedOrigins))+".com")
			}
		}),
	} {
		assert.NoError(t, v.Validate(msg), name)
	}
}

func TestWidgetRules_Refuse(t *testing.T) {
	v := newTestValidator(t)
	over, offOver, capOver, zero, neg := int32(widget.MaxRadius+1), int32(widget.MaxEdgeOffset+1), int32(widget.MaxDailyRunCap+1), int32(0), int32(-1)
	palette := func(value string) *widgetv1.CreateWidgetRequest {
		return widgetConfig(func(c *widgetv1.WidgetConfig) { c.Theme.Dark.Text = value })
	}
	cases := map[string]*widgetv1.CreateWidgetRequest{
		"no agent": createWidget(func(r *widgetv1.CreateWidgetRequest) { r.AgentId = "" }),
		"no name":  createWidget(func(r *widgetv1.CreateWidgetRequest) { r.Name = "  " }),
		"too many origins": createWidget(func(r *widgetv1.CreateWidgetRequest) {
			for i := range widget.MaxOrigins + 1 {
				r.AllowedOrigins = append(r.AllowedOrigins, "https://a"+strings.Repeat("b", i)+".com")
			}
		}),
		"duplicate origin": createWidget(func(r *widgetv1.CreateWidgetRequest) {
			r.AllowedOrigins = []string{"https://a.com", "https://a.com"}
		}),
		"long origin":          createWidget(func(r *widgetv1.CreateWidgetRequest) { r.AllowedOrigins = []string{long(widget.MaxOriginLen + 1)} }),
		"zero cap":             createWidget(func(r *widgetv1.CreateWidgetRequest) { r.DailyRunCap = &zero }),
		"huge cap":             createWidget(func(r *widgetv1.CreateWidgetRequest) { r.DailyRunCap = &capOver }),
		"css color":            palette("red"),
		"short color":          palette("#fff"),
		"css injection":        palette("#ffffff;background:url(x)"),
		"color with a newline": palette("#ffffff\n"),
		"radius over":          widgetConfig(func(c *widgetv1.WidgetConfig) { c.Theme.Radius = &over }),
		"radius negative":      widgetConfig(func(c *widgetv1.WidgetConfig) { c.Theme.Radius = &neg }),
		"offset over":          widgetConfig(func(c *widgetv1.WidgetConfig) { c.EdgeOffset = &offOver }),
		"unknown font":         widgetConfig(func(c *widgetv1.WidgetConfig) { c.Theme.Font = 99 }),
		"unknown layout":       widgetConfig(func(c *widgetv1.WidgetConfig) { c.Layout = 99 }),
		"unknown side":         widgetConfig(func(c *widgetv1.WidgetConfig) { c.Side = 99 }),
		"long launcher text":   widgetConfig(func(c *widgetv1.WidgetConfig) { c.LauncherText = long(widget.MaxLauncherTextLen + 1) }),
		"long privacy link":    widgetConfig(func(c *widgetv1.WidgetConfig) { c.PrivacyUrl = long(widget.MaxLinkLen + 1) }),
		"long contact link":    widgetConfig(func(c *widgetv1.WidgetConfig) { c.ContactUrl = long(widget.MaxLinkLen + 1) }),
		"long sign-in link":    widgetConfig(func(c *widgetv1.WidgetConfig) { c.SignInUrl = long(widget.MaxLinkLen + 1) }),
		"long logo link":       widgetConfig(func(c *widgetv1.WidgetConfig) { c.LogoUrl = long(widget.MaxLinkLen + 1) }),
		"long title":           texts(func(x *widgetv1.WidgetTexts) { x.Title = long(widget.MaxTitleLen + 1) }),
		"long greeting":        texts(func(x *widgetv1.WidgetTexts) { x.Greeting = long(widget.MaxGreetingLen + 1) }),
		"long lead":            texts(func(x *widgetv1.WidgetTexts) { x.Lead = long(widget.MaxLeadLen + 1) }),
		"long suggestion":      texts(func(x *widgetv1.WidgetTexts) { x.Suggestions = []string{long(widget.MaxSuggestionLen + 1)} }),
		"empty suggestion":     texts(func(x *widgetv1.WidgetTexts) { x.Suggestions = []string{""} }),
		"too many suggestions": texts(func(x *widgetv1.WidgetTexts) { x.Suggestions = []string{"a", "b", "c", "d", "e"} }),
		"unknown locale": widgetConfig(func(c *widgetv1.WidgetConfig) {
			c.Texts = map[string]*widgetv1.WidgetTexts{"fr-FR": {}}
		}),
	}
	require.NotEmpty(t, cases)
	for name, msg := range cases {
		assert.Error(t, v.Validate(msg), name)
		update := &widgetv1.UpdateWidgetRequest{
			Id: msg.AgentId, Name: msg.Name, AllowedOrigins: msg.AllowedOrigins, DailyRunCap: msg.DailyRunCap, Config: msg.Config,
		}
		assert.Error(t, v.Validate(update), "update: "+name)
	}
}

func TestWidgetRules_LocalesMatchTheDomain(t *testing.T) {
	v := newTestValidator(t)
	for _, locale := range widget.Locales {
		assert.NoError(t, v.Validate(widgetConfig(func(c *widgetv1.WidgetConfig) {
			c.Texts = map[string]*widgetv1.WidgetTexts{locale: {}}
		})), locale)
	}
}
