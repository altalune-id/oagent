package boot

import (
	"context"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/widget"
)

type widgetAgents struct{ agents *agent.Service }

var _ widget.Agents = widgetAgents{}

// Resolve names publicID's agent and its tenant.
func (w widgetAgents) Resolve(ctx context.Context, publicID string) (widget.AgentRef, bool, error) {
	r, err := w.agents.Resolve(ctx, publicID)
	if err != nil {
		return widget.AgentRef{}, false, notFoundIsAbsent(err)
	}
	return widget.AgentRef{ID: r.ID, OrgID: r.OrgID, ProjectID: r.ProjectID}, true, nil
}

// PublicID names an agent of the org on ctx.
func (w widgetAgents) PublicID(ctx context.Context, id uuid.UUID) (string, error) {
	a, err := w.agents.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return a.PublicID, nil
}

// CostLimit reports the cost limit per run of the agent's latest published version.
func (w widgetAgents) CostLimit(ctx context.Context, id uuid.UUID) (published bool, cents int32, err error) {
	vs, err := w.agents.Versions(ctx, id, 1)
	if err != nil || len(vs) == 0 {
		return false, 0, err
	}
	return true, vs[0].Config.MaxCostCents, nil
}

// NOTE: an embed host serves the loader and the browser API too, so every snippet names it.
func widgetServer(cfg config.Config) widget.ServerInfo {
	host := cfg.Widget.EmbedHost
	info := widget.ServerInfo{PageEmbed: host != "" || cfg.Mode != config.ModeCloud, DirectLink: host != "", ScriptURL: cfg.Widget.ScriptURL}
	u, err := url.Parse(cfg.HTTP.BaseURL)
	if err != nil || u.Host == "" {
		return info
	}
	if host != "" {
		u.Host = host
	}
	info.BaseURL = u.Scheme + "://" + u.Host + strings.TrimRight(cfg.HTTP.BasePath, "/")
	return info
}

// SECURITY: widget tokens are signed with the configured secret or not at all, never with the random fallback of the cookies.
func widgetSecret(cfg config.Config) string {
	if !cfg.StateSecretUsable() {
		return ""
	}
	return cfg.HTTP.StateSecret
}
