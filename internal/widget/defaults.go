package widget

import (
	"time"

	"altalune.id/oagent/internal/kernel/ratelimit"
)

// The recommended widget settings and the ranges the proto rules repeat.
const (
	RecommendedDailyRunCap = 200
	MaxDailyRunCap         = 1000000
	MaxOrigins             = 20
	MaxOriginLen           = 262
	RecommendedRadius      = 16
	MaxRadius              = 24
	RecommendedEdgeOffset  = 20
	MaxEdgeOffset          = 100
	MaxTitleLen            = 40
	MaxGreetingLen         = 80
	MaxLeadLen             = 120
	MaxLauncherTextLen     = 24
	MaxSuggestions         = 4
	MaxSuggestionLen       = 80
	MaxLinkLen             = 2048
	// MaxMessageIDLen bounds the id a visitor's browser gives its message, which is stored and read back with it.
	MaxMessageIDLen = 128
)

const (
	sessionLife = 15 * time.Minute
	// NOTE: a ticket only opens anonymous sessions, and the epoch and both switches are read at each use.
	ticketLife = 12 * time.Hour
)

// LogoutTimeout bounds a logout once it no longer follows the browser's request.
const LogoutTimeout = 10 * time.Second

// Locales are the languages a widget's texts may be written in.
var Locales = []string{"en-US", "id-ID"} //nolint:gochecknoglobals // a fixed list the proto rule repeats.

// RecommendedConfig is the look a widget has where its settings are unset.
func RecommendedConfig() Config {
	radius, offset := int32(RecommendedRadius), int32(RecommendedEdgeOffset)
	return Config{
		Layout: LayoutBubble, Side: SideRight, EdgeOffset: &offset,
		Theme: Theme{
			Light:  Palette{Accent: "#18181b", Surface: "#ffffff", Text: "#18181b"},
			Dark:   Palette{Accent: "#f4f4f5", Surface: "#1c1c1f", Text: "#f4f4f5"},
			Radius: &radius, Font: FontSite,
		},
	}
}

// LimitRules are the rate limits of the widget's browser routes, counted per client IP, per widget and per visitor.
type LimitRules struct {
	ConfigIP, ConfigWidget                  ratelimit.Rule
	SessionIP, SessionWidget, SessionSecret ratelimit.Rule
	LogoutIP                                ratelimit.Rule
	RunIP, RunWidget, RunVisitor            ratelimit.Rule
}

// Limits are the recommended rules, each a count a minute, all at once at most.
func Limits() LimitRules {
	rule := func(name string, perMinute int) ratelimit.Rule {
		return ratelimit.Rule{Name: name, Rate: perMinute, Per: time.Minute, Burst: perMinute}
	}
	return LimitRules{
		ConfigIP: rule("widget-config-ip", 120), ConfigWidget: rule("widget-config", 3000),
		SessionIP: rule("widget-session-ip", 10), SessionWidget: rule("widget-session", 120), SessionSecret: rule("widget-session-visitor", 10),
		LogoutIP: rule("widget-logout-ip", 20),
		RunIP:    rule("widget-run-ip", 120), RunWidget: rule("widget-run", 1200), RunVisitor: rule("widget-run-visitor", 60),
	}
}
