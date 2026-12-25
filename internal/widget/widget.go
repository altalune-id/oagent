// Package widget models the chat widget that puts an agent on a website: who may chat, where it loads and how it looks.
package widget

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/nanoid"
)

// Layout is how the chat is placed on a page.
type Layout string

// The layouts.
const (
	LayoutBubble    Layout = "bubble"
	LayoutPanel     Layout = "panel"
	LayoutContainer Layout = "container"
	LayoutPage      Layout = "page"
)

// Side is the page edge the launcher sits on.
type Side string

// The sides.
const (
	SideLeft  Side = "left"
	SideRight Side = "right"
)

// Font is the widget's typeface.
type Font string

// The fonts.
const (
	FontSite   Font = "site"
	FontSystem Font = "system"
)

// Palette is the colors of one scheme as #rrggbb; an empty color is the recommended one.
type Palette struct {
	Accent  string `json:"accent,omitempty"`
	Surface string `json:"surface,omitempty"`
	Text    string `json:"text,omitempty"`
}

// Theme is the widget's colors and shape.
type Theme struct {
	Light  Palette `json:"light,omitzero"`
	Dark   Palette `json:"dark,omitzero"`
	Radius *int32  `json:"radius,omitempty"`
	Font   Font    `json:"font,omitempty"`
}

// Texts is the copy of one language; an empty field is the widget's own text.
type Texts struct {
	Title       string   `json:"title,omitempty"`
	Greeting    string   `json:"greeting,omitempty"`
	Lead        string   `json:"lead,omitempty"`
	Suggestions []string `json:"suggestions,omitempty"`
}

// Config is the widget's look, copy and links; unset fields are recommended values.
type Config struct {
	Layout       Layout           `json:"layout,omitempty"`
	Side         Side             `json:"side,omitempty"`
	LauncherText string           `json:"launcher_text,omitempty"`
	EdgeOffset   *int32           `json:"edge_offset,omitempty"`
	Theme        Theme            `json:"theme,omitzero"`
	Texts        map[string]Texts `json:"texts,omitempty"`
	PrivacyURL   string           `json:"privacy_url,omitempty"`
	ContactURL   string           `json:"contact_url,omitempty"`
	SignInURL    string           `json:"sign_in_url,omitempty"`
	// LogoURL is the picture on the launcher and header; the server never fetches it.
	LogoURL string `json:"logo_url,omitempty"`
}

// Effective returns c with the recommended values in place of the unset ones.
func (c Config) Effective() Config {
	r := RecommendedConfig()
	c.Layout = cmp.Or(c.Layout, r.Layout)
	c.Side = cmp.Or(c.Side, r.Side)
	c.EdgeOffset = cmp.Or(c.EdgeOffset, r.EdgeOffset)
	c.Theme.Light = c.Theme.Light.or(r.Theme.Light)
	c.Theme.Dark = c.Theme.Dark.or(r.Theme.Dark)
	c.Theme.Radius = cmp.Or(c.Theme.Radius, r.Theme.Radius)
	c.Theme.Font = cmp.Or(c.Theme.Font, r.Theme.Font)
	return c
}

func (p Palette) or(d Palette) Palette {
	return Palette{Accent: cmp.Or(p.Accent, d.Accent), Surface: cmp.Or(p.Surface, d.Surface), Text: cmp.Or(p.Text, d.Text)}
}

// Settings is the editable part of a widget; an update replaces all of it.
type Settings struct {
	Name           string
	Enabled        bool
	AllowAnonymous bool
	AllowSigned    bool
	DirectLink     bool
	AllowedOrigins []string
	DailyRunCap    *int32
	Config         Config
}

// Widget is the aggregate root: one agent's presence on websites.
type Widget struct {
	ID, OrgID, ProjectID, AgentID uuid.UUID
	PublicID                      string
	Settings
	// TokenEpoch is carried by every session token; raising it ends them all.
	TokenEpoch           int32
	CreatedAt, UpdatedAt time.Time
}

// AgentRef names an agent and the tenant it belongs to.
type AgentRef struct {
	ID        uuid.UUID
	OrgID     uuid.UUID
	ProjectID uuid.UUID
}

// Ref names a widget, its agent and the tenant they belong to, before any row is read.
type Ref struct {
	ID        uuid.UUID
	OrgID     uuid.UUID
	ProjectID uuid.UUID
	AgentID   uuid.UUID
}

// New enforces creation invariants and returns the agent's widget.
func New(agent AgentRef, s Settings, now time.Time) (*Widget, error) {
	publicID, err := nanoid.New(21)
	if err != nil {
		return nil, err
	}
	now = now.UTC().Truncate(time.Microsecond)
	w := &Widget{
		ID: uuid.Must(uuid.NewV7()), PublicID: publicID,
		OrgID: agent.OrgID, ProjectID: agent.ProjectID, AgentID: agent.ID, CreatedAt: now,
	}
	if err := w.Update(s, now); err != nil {
		return nil, err
	}
	return w, nil
}

// Update replaces the widget's settings, or changes nothing and says why they are refused.
func (w *Widget) Update(s Settings, now time.Time) error {
	s.Name = strings.TrimSpace(s.Name)
	for _, origin := range s.AllowedOrigins {
		if err := checkOrigin(origin); err != nil {
			return err
		}
	}
	if err := checkLinks(s.Config); err != nil {
		return err
	}
	if s.AllowAnonymous && s.DailyRunCap == nil {
		return apperror.Invalid("daily_run_cap", apperror.FieldRequired)
	}
	s.AllowedOrigins = slices.Clone(s.AllowedOrigins)
	w.Settings = s
	w.UpdatedAt = now.UTC().Truncate(time.Microsecond)
	return nil
}
