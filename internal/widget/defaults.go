package widget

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
)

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
