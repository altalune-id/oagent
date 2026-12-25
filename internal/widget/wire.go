package widget

import widgetv1 "altalune.id/oagent/gen/go/widget/v1"

type settingsRequest interface {
	GetName() string
	GetEnabled() bool
	GetAllowAnonymous() bool
	GetAllowSigned() bool
	GetDirectLink() bool
	GetAllowedOrigins() []string
	GetConfig() *widgetv1.WidgetConfig
}

func settingsFrom(m settingsRequest) Settings {
	s := Settings{
		Name: m.GetName(), Enabled: m.GetEnabled(), AllowAnonymous: m.GetAllowAnonymous(), AllowSigned: m.GetAllowSigned(),
		DirectLink: m.GetDirectLink(), AllowedOrigins: m.GetAllowedOrigins(), Config: configFrom(m.GetConfig()),
	}
	switch r := m.(type) {
	case *widgetv1.CreateWidgetRequest:
		s.DailyRunCap = r.DailyRunCap
	case *widgetv1.UpdateWidgetRequest:
		s.DailyRunCap = r.DailyRunCap
	}
	return s
}

//nolint:gochecknoglobals // fixed wire maps.
var (
	layouts = map[widgetv1.WidgetLayout]Layout{
		widgetv1.WidgetLayout_WIDGET_LAYOUT_BUBBLE: LayoutBubble, widgetv1.WidgetLayout_WIDGET_LAYOUT_PANEL: LayoutPanel,
		widgetv1.WidgetLayout_WIDGET_LAYOUT_CONTAINER: LayoutContainer, widgetv1.WidgetLayout_WIDGET_LAYOUT_PAGE: LayoutPage,
	}
	sides = map[widgetv1.WidgetSide]Side{
		widgetv1.WidgetSide_WIDGET_SIDE_LEFT: SideLeft, widgetv1.WidgetSide_WIDGET_SIDE_RIGHT: SideRight,
	}
	fonts = map[widgetv1.WidgetFont]Font{
		widgetv1.WidgetFont_WIDGET_FONT_SITE: FontSite, widgetv1.WidgetFont_WIDGET_FONT_SYSTEM: FontSystem,
	}
)

func wireOf[K, V comparable](m map[K]V, v V) K {
	for k, got := range m {
		if got == v {
			return k
		}
	}
	var zero K
	return zero
}

func configFrom(c *widgetv1.WidgetConfig) Config {
	theme := c.GetTheme()
	out := Config{
		Layout: layouts[c.GetLayout()], Side: sides[c.GetSide()], LauncherText: c.GetLauncherText(),
		Theme: Theme{
			Light: paletteFrom(theme.GetLight()), Dark: paletteFrom(theme.GetDark()), Font: fonts[theme.GetFont()],
		},
		PrivacyURL: c.GetPrivacyUrl(), ContactURL: c.GetContactUrl(), SignInURL: c.GetSignInUrl(), LogoURL: c.GetLogoUrl(),
	}
	if c != nil {
		out.EdgeOffset = c.EdgeOffset
	}
	if theme != nil {
		out.Theme.Radius = theme.Radius
	}
	for locale, t := range c.GetTexts() {
		if out.Texts == nil {
			out.Texts = map[string]Texts{}
		}
		out.Texts[locale] = Texts{Title: t.GetTitle(), Greeting: t.GetGreeting(), Lead: t.GetLead(), Suggestions: t.GetSuggestions()}
	}
	return out
}

func paletteFrom(p *widgetv1.WidgetPalette) Palette {
	return Palette{Accent: p.GetAccent(), Surface: p.GetSurface(), Text: p.GetText()}
}

func paletteToProto(p Palette) *widgetv1.WidgetPalette {
	if p == (Palette{}) {
		return nil
	}
	return &widgetv1.WidgetPalette{Accent: p.Accent, Surface: p.Surface, Text: p.Text}
}

func configToProto(c Config) *widgetv1.WidgetConfig {
	out := &widgetv1.WidgetConfig{
		Layout: wireOf(layouts, c.Layout), Side: wireOf(sides, c.Side), LauncherText: c.LauncherText, EdgeOffset: c.EdgeOffset,
		PrivacyUrl: c.PrivacyURL, ContactUrl: c.ContactURL, SignInUrl: c.SignInURL, LogoUrl: c.LogoURL,
	}
	if t := c.Theme; t != (Theme{}) {
		out.Theme = &widgetv1.WidgetTheme{
			Light: paletteToProto(t.Light), Dark: paletteToProto(t.Dark), Radius: t.Radius, Font: wireOf(fonts, t.Font),
		}
	}
	for locale, t := range c.Texts {
		if out.Texts == nil {
			out.Texts = map[string]*widgetv1.WidgetTexts{}
		}
		out.Texts[locale] = &widgetv1.WidgetTexts{Title: t.Title, Greeting: t.Greeting, Lead: t.Lead, Suggestions: t.Suggestions}
	}
	return out
}

func defaultsToProto() *widgetv1.WidgetDefaults {
	return &widgetv1.WidgetDefaults{
		Config: configToProto(RecommendedConfig()), DailyRunCap: RecommendedDailyRunCap,
		MaxDailyRunCap: MaxDailyRunCap, MaxOrigins: MaxOrigins,
	}
}
